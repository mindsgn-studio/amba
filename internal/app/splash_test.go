package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

type fakeDependencies struct {
	installed bool
	stages    []string
	err       error
}

func (f *fakeDependencies) Install(ctx context.Context, report func(stage string, fraction float64)) error {
	f.installed = true
	if f.err != nil {
		return f.err
	}
	report("Downloading the speech model: 50%", 0.5)
	f.stages = append(f.stages, "Downloading the speech model: 50%")
	report("Speech model is ready.", 1)
	f.stages = append(f.stages, "Speech model is ready.")
	return nil
}

type fakeUpdateChecker struct {
	checked bool
	info    UpdateInfo
	err     error
	onCheck func()
}

func (f *fakeUpdateChecker) Check(ctx context.Context) (UpdateInfo, error) {
	f.checked = true
	if f.onCheck != nil {
		f.onCheck()
	}
	return f.info, f.err
}

func TestSplashViewShowsLogoAndStatus(t *testing.T) {
	application := newTestApp(t)
	application.startSplash()

	tester := ui.NewTester(application.View, 1040, 780)
	tester.Frame()

	if !tester.HasText("Amba") {
		t.Error("splash screen does not show the app name")
	}
	if !tester.HasText("Looking for audiobooks…") {
		t.Errorf("splash screen does not show its stage: %q", tester.Texts())
	}
	if splashLogo == nil {
		t.Fatal("splash logo was not decoded")
	}
	info, ok := tester.Access("Amba logo")
	if !ok {
		t.Fatalf("splash screen has no accessible logo: %q", tester.Texts())
	}
	if info.Role != ui.RoleImage {
		t.Errorf("logo role = %v, want image", info.Role)
	}
}

func TestSplashPreparesDependenciesChecksUpdatesAndOpensLibrary(t *testing.T) {
	application := newTestApp(t)
	deps := &fakeDependencies{}
	updates := &fakeUpdateChecker{
		info: UpdateInfo{Version: "0.5.0"},
		onCheck: func() {
			if application.splash.stage != "Checking for updates…" {
				t.Errorf("stage during update check = %q", application.splash.stage)
			}
			if len(deps.stages) != 2 {
				t.Errorf("dependency stages = %v, want two progress reports", deps.stages)
			}
		},
	}
	application.deps = deps
	application.updates = updates
	application.version = "0.5.0"
	application.startSplash()

	tester := ui.NewTester(application.View, 1040, 780)
	tester.Frame()

	application.prepareStartup(context.Background())

	if !deps.installed {
		t.Error("startup did not install dependencies")
	}
	if !updates.checked {
		t.Error("startup did not check for updates")
	}
	if application.splash.phase != splashFading {
		t.Fatalf("splash phase = %v, want fading", application.splash.phase)
	}
	tester.Frame()
	if !tester.HasText("Amba is up to date.") {
		t.Errorf("splash does not show the update result: %q", tester.Texts())
	}

	// The splash stays until the fade finishes.
	tester.Advance(splashFadeDuration / 2)
	if application.router.Path() == "/library" {
		t.Error("splash left before its fade finished")
	}
	tester.Advance(splashFadeDuration)
	if application.router.Path() != "/library" {
		t.Errorf("route after fade = %q, want /library", application.router.Path())
	}
	if !tester.HasText("Your shelf is empty") {
		t.Errorf("library did not open after the splash: %q", tester.Texts())
	}
	if tester.HasText("Amba is up to date.") {
		t.Error("splash stayed on screen after the fade")
	}
}

func TestSplashShowsAvailableUpdate(t *testing.T) {
	application := newTestApp(t)
	application.deps = &fakeDependencies{}
	application.updates = &fakeUpdateChecker{info: UpdateInfo{Version: "v9.9.9"}}
	application.version = "0.5.0"
	application.startSplash()

	tester := ui.NewTester(application.View, 1040, 780)
	tester.Frame()
	application.prepareStartup(context.Background())
	tester.Frame()

	if !tester.HasText("Update available: v9.9.9") {
		t.Errorf("splash does not show the available update: %q", tester.Texts())
	}
	tester.Advance(splashFadeDuration + splashFadeDuration/2)
	if application.router.Path() != "/library" {
		t.Errorf("route after fade = %q, want /library", application.router.Path())
	}
}

func TestSplashUpdateFailureStillOpensLibrary(t *testing.T) {
	application := newTestApp(t)
	application.deps = &fakeDependencies{}
	application.updates = &fakeUpdateChecker{err: errors.New("offline")}
	application.version = "0.5.0"
	application.startSplash()

	tester := ui.NewTester(application.View, 1040, 780)
	tester.Frame()
	application.prepareStartup(context.Background())
	tester.Frame()

	if !tester.HasText("Could not check for updates.") {
		t.Errorf("splash does not report the failed update check: %q", tester.Texts())
	}
	tester.Advance(splashFadeDuration + splashFadeDuration/2)
	if application.router.Path() != "/library" {
		t.Errorf("route after fade = %q, want /library", application.router.Path())
	}
}

func TestSplashDependencyFailureStillOpensLibrary(t *testing.T) {
	application := newTestApp(t)
	deps := &fakeDependencies{err: errors.New("download failed")}
	application.deps = deps
	application.updates = &fakeUpdateChecker{info: UpdateInfo{Version: "0.5.0"}}
	application.version = "0.5.0"
	application.startSplash()

	tester := ui.NewTester(application.View, 1040, 780)
	tester.Frame()
	application.prepareStartup(context.Background())

	if application.splash.dependencyErr == nil {
		t.Error("dependency failure was not recorded")
	}
	if !deps.installed {
		t.Error("startup did not attempt the dependency install")
	}
	tester.Frame()
	tester.Advance(splashFadeDuration + splashFadeDuration/2)
	if application.router.Path() != "/library" {
		t.Errorf("route after fade = %q, want /library", application.router.Path())
	}
}

func TestHTTPUpdateChecker(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.2.3"}`))
	}))
	defer srv.Close()

	checker := httpUpdateChecker{url: srv.URL + "/latest.json", client: srv.Client()}
	info, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if gotPath != "/latest.json" {
		t.Errorf("path = %q", gotPath)
	}
	if info.Version != "1.2.3" {
		t.Errorf("version = %q, want 1.2.3", info.Version)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	if _, err := (httpUpdateChecker{url: bad.URL, client: bad.Client()}).Check(context.Background()); err == nil {
		t.Error("expected an error for a failed update check")
	}
}

func TestNewerVersion(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"0.5.0", "0.4.0", true},
		{"0.4.0", "0.5.0", false},
		{"0.5.0", "0.5.0", false},
		{"v0.5.0", "0.5.0", false},
		{"0.10.0", "0.9.0", true},
		{"1.0.0", "0.9.9", true},
		{"not-a-version", "0.5.0", false},
		{"1.0.0", "", true},
	}
	for _, test := range tests {
		if got := newerVersion(test.latest, test.current); got != test.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", test.latest, test.current, got, test.want)
		}
	}
}

func TestDefaultUpdateURLIsMockLink(t *testing.T) {
	if DefaultUpdateURL == "" {
		t.Fatal("DefaultUpdateURL is empty")
	}
	if got := DefaultConfig().UpdateURL; got != DefaultUpdateURL {
		t.Errorf("DefaultConfig().UpdateURL = %q, want %q", got, DefaultUpdateURL)
	}
}
