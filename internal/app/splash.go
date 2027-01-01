package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/mindsgn-studio/amba/internal/transcribe"
	"github.com/mindsgn-studio/amba/resources"
)

const (
	// DefaultUpdateURL is a mock update manifest link used until Amba
	// publishes a real release manifest.
	DefaultUpdateURL = "https://updates.amba.example/amba/latest.json"

	splashFadeDuration = 350 * time.Millisecond
	updateCheckTimeout = 3 * time.Second
	maxManifestBytes   = 64 << 10
)

var splashLogo = decodeSplashLogo()

func decodeSplashLogo() ui.ImageSource {
	if image, err := ui.DecodeImage(resources.Logo); err == nil {
		return image
	}
	if image, err := ui.DecodeImage(resources.Icon); err == nil {
		return image
	}
	return nil
}

type splashPhase int

const (
	splashLoading splashPhase = iota
	splashFading
	splashDone
)

type updateStatus int

const (
	updateNone updateStatus = iota
	updateChecking
	updateCurrent
	updateAvailable
	updateFailed
)

type splashState struct {
	phase         splashPhase
	stage         string
	fraction      float64
	fadeStarted   bool
	update        updateStatus
	latestVersion string
	dependencyErr error
}

type dependencyInstaller interface {
	Install(ctx context.Context, report func(stage string, fraction float64)) error
}

type modelDependencies struct {
	service *transcribe.Service
}

func (d modelDependencies) Install(ctx context.Context, report func(stage string, fraction float64)) error {
	return d.service.EnsureModel(ctx, func(progress transcribe.Progress) {
		report(progress.Stage, progress.Fraction)
	})
}

// UpdateInfo is the latest release described by an update link.
type UpdateInfo struct {
	Version string `json:"version"`
}

type updateChecker interface {
	Check(ctx context.Context) (UpdateInfo, error)
}

type httpUpdateChecker struct {
	url    string
	client *http.Client
}

func newUpdateChecker(url string) updateChecker {
	return httpUpdateChecker{url: url, client: &http.Client{Timeout: updateCheckTimeout}}
}

func (c httpUpdateChecker) Check(ctx context.Context) (UpdateInfo, error) {
	url := strings.TrimSpace(c.url)
	if url == "" {
		return UpdateInfo{}, errors.New("update link is empty")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("build update request: %w", err)
	}
	req.Header.Set("User-Agent", "Amba-Read-Along")
	req.Header.Set("Accept", "application/json")

	client := c.client
	if client == nil {
		client = &http.Client{Timeout: updateCheckTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("fetch update manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("update link returned HTTP %d", resp.StatusCode)
	}

	var info UpdateInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&info); err != nil {
		return UpdateInfo{}, fmt.Errorf("decode update manifest: %w", err)
	}
	if strings.TrimSpace(info.Version) == "" {
		return UpdateInfo{}, errors.New("update manifest has no version")
	}
	return info, nil
}

// startSplash shows the splash screen at the start of the app.
func (a *App) startSplash() {
	a.splash = splashState{phase: splashLoading, stage: "Looking for audiobooks…", fraction: -1}
	a.scanning = true
	a.scanStage = "Looking for audiobooks…"
	a.router.Replace("/")
}

// prepareStartup runs the splash background work in order: find the books,
// prepare dependencies, check for updates, then fade to the library.
func (a *App) prepareStartup(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	books, scanErr := a.scanBooks()
	if ctx.Err() != nil {
		return
	}
	a.Update(func() {
		a.applyBooks(books, scanErr)
		a.splash.stage = "Preparing dependencies…"
		a.splash.fraction = -1
	})

	if a.deps != nil {
		installErr := a.deps.Install(ctx, func(stage string, fraction float64) {
			if stage == "" || ctx.Err() != nil {
				return
			}
			a.Update(func() {
				a.splash.stage = stage
				a.splash.fraction = fraction
			})
		})
		if ctx.Err() != nil {
			return
		}
		if installErr != nil {
			a.Update(func() {
				a.splash.dependencyErr = installErr
				a.splash.stage = "Could not download dependencies. Continuing without them."
				a.splash.fraction = -1
			})
		}
	}

	a.Update(func() {
		a.splash.stage = "Checking for updates…"
		a.splash.fraction = -1
		a.splash.update = updateChecking
	})

	var (
		info      UpdateInfo
		updateErr error
	)
	if a.updates != nil {
		info, updateErr = a.updates.Check(ctx)
	}
	if ctx.Err() != nil {
		return
	}

	a.Update(func() {
		switch {
		case updateErr != nil:
			a.splash.update = updateFailed
			a.splash.stage = "Could not check for updates."
		case newerVersion(info.Version, a.version):
			a.splash.update = updateAvailable
			a.splash.latestVersion = info.Version
			a.splash.stage = "Update available: " + versionLabel(info.Version)
		default:
			a.splash.update = updateCurrent
			a.splash.stage = "Amba is up to date."
		}
		a.splash.phase = splashFading
	})
}

func versionLabel(version string) string {
	trimmed := strings.TrimSpace(version)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	if trimmed == "" {
		return strings.TrimSpace(version)
	}
	return "v" + trimmed
}

func newerVersion(latest, current string) bool {
	newer, ok := parseVersion(latest)
	if !ok {
		return false
	}
	installed, ok := parseVersion(current)
	if !ok {
		return true
	}
	for i := range newer {
		if newer[i] != installed[i] {
			return newer[i] > installed[i]
		}
	}
	return false
}

func parseVersion(value string) ([3]int, bool) {
	var parts [3]int
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "v")
	value = strings.TrimPrefix(value, "V")
	if i := strings.IndexAny(value, "-+"); i >= 0 {
		value = value[:i]
	}
	if value == "" {
		return parts, false
	}
	fields := strings.Split(value, ".")
	if len(fields) > len(parts) {
		return parts, false
	}
	for i, field := range fields {
		number, err := strconv.Atoi(field)
		if err != nil || number < 0 {
			return parts, false
		}
		parts[i] = number
	}
	return parts, true
}

// loadingView is the splash screen shown while startup work runs. It fades
// out when the work is done, and then the library opens.
func (a *App) loadingView(c *ui.Context) {
	theme := c.Theme()

	stage := a.splash.stage
	if stage == "" {
		stage = "Starting Amba…"
	}
	loading := a.splash.phase == splashLoading
	showProgress := loading && a.splash.fraction >= 0 && a.splash.fraction < 1

	splash := ui.Column(c).Key("splash").Fill().Background(theme.Background).Center().Gap(14).Padding(32)
	fade := ui.Animation{Duration: splashFadeDuration, Ease: ui.EaseInOut, NonMotion: true}
	opacity := float32(1)
	if a.splash.phase == splashFading || a.splash.phase == splashDone {
		if !a.splash.fadeStarted {
			_ = splash.Jump("splash-opacity", 1)
			a.splash.fadeStarted = true
		}
		opacity = splash.AnimateTo("splash-opacity", 0, fade)
	}
	splash.Opacity(opacity)

	splash.Children(func() {
		if splashLogo != nil {
			ui.Image(c, splashLogo).Width(132).Height(140).Fit(ui.Contain).Label("Amba logo")
		}
		ui.Text(c, "Amba").FontSize(30).Bold()
		ui.Text(c, "Listen and read along").FontSize(14).TextColor(theme.TextMuted)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if loading {
				ui.Spinner(c).Width(18).Height(18)
			}
			ui.Text(c, stage).FontSize(13).TextColor(theme.TextMuted).Role(ui.RoleStatus)
		})
		if showProgress {
			ui.Progress(c, a.splash.fraction).Height(5).Width(260)
		}
	})

	if a.splash.phase == splashFading && splash.Arrived("splash-opacity") {
		a.splash.phase = splashDone
		a.router.Replace("/library")
	}
}
