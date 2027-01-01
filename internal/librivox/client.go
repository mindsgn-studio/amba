package librivox

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is the LibriVox site root.
	DefaultBaseURL = "https://librivox.org"
	// DefaultUserAgent identifies the scraper to LibriVox.
	DefaultUserAgent = "AmbaLibriVoxScraper/1.0 (+https://github.com/mindsgn-studio/amba)"

	maxResponseBytes = 16 << 20
	maxRetryWait     = 30 * time.Second
)

// ClientOptions configures an HTTP Client.
type ClientOptions struct {
	// BaseURL is the site root. It defaults to DefaultBaseURL.
	BaseURL string
	// HTTPClient is used for requests. It defaults to a client with a 30s timeout.
	HTTPClient *http.Client
	// UserAgent is sent with every request.
	UserAgent string
	// Delay is the minimum time between request starts. Zero means no delay.
	Delay time.Duration
	// MaxAttempts is the number of tries for a request. Values below one mean 4.
	MaxAttempts int
	// RetryBase is the first retry wait; it doubles on each retry.
	RetryBase time.Duration
}

// Client fetches and parses LibriVox search and book pages.
type Client struct {
	baseURL     string
	http        *http.Client
	userAgent   string
	delay       time.Duration
	maxAttempts int
	retryBase   time.Duration

	mu          sync.Mutex
	lastRequest time.Time
}

// NewClient creates a Client with defaults for zero options.
func NewClient(opts ClientOptions) *Client {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" {
		userAgent = DefaultUserAgent
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 4
	}
	retryBase := opts.RetryBase
	if retryBase <= 0 {
		retryBase = 2 * time.Second
	}
	return &Client{
		baseURL:     baseURL,
		http:        httpClient,
		userAgent:   userAgent,
		delay:       opts.Delay,
		maxAttempts: maxAttempts,
		retryBase:   retryBase,
	}
}

// ListingPage fetches one page of the title browse listing. The site's
// search page loads results from this JSON endpoint through AJAX, so the
// request needs the X-Requested-With header.
func (c *Client) ListingPage(ctx context.Context, page int) (ListingPage, error) {
	if page < 1 {
		return ListingPage{}, fmt.Errorf("listing page %d: page must be positive", page)
	}
	params := url.Values{}
	params.Set("primary_key", "0")
	params.Set("search_category", "title")
	params.Set("sub_category", "")
	params.Set("search_page", strconv.Itoa(page))
	params.Set("search_order", "catalog_date")
	params.Set("project_type", "either")

	endpoint := c.baseURL + "/search/get_results?" + params.Encode()
	data, err := c.get(ctx, endpoint, true)
	if err != nil {
		return ListingPage{}, fmt.Errorf("fetch listing page %d: %w", page, err)
	}
	result, err := ParseSearchResponse(data)
	if err != nil {
		return ListingPage{}, fmt.Errorf("parse listing page %d: %w", page, err)
	}
	if result.Page == 0 {
		result.Page = page
	}
	return result, nil
}

// BookPage fetches and parses one book page.
func (c *Client) BookPage(ctx context.Context, bookURL string) (Book, error) {
	bookURL = strings.TrimSpace(bookURL)
	u, err := url.Parse(bookURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Book{}, fmt.Errorf("invalid book URL %q", bookURL)
	}
	data, err := c.get(ctx, bookURL, false)
	if err != nil {
		return Book{}, fmt.Errorf("fetch book %s: %w", bookURL, err)
	}
	book, err := ParseBookPage(data)
	if err != nil {
		return Book{}, fmt.Errorf("parse book %s: %w", bookURL, err)
	}
	book.URL = bookURL
	book.Slug = SlugFromURL(bookURL)
	return book, nil
}

func (c *Client) get(ctx context.Context, endpoint string, ajax bool) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		if err := c.waitDelay(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
		if ajax {
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			if attempt == c.maxAttempts {
				break
			}
			if err := sleepContext(ctx, c.backoff(attempt, 0)); err != nil {
				return nil, err
			}
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("read response: %w", readErr)
			if attempt == c.maxAttempts {
				break
			}
			if err := sleepContext(ctx, c.backoff(attempt, 0)); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return body, nil
		}
		lastErr = fmt.Errorf("GET %s: status %d", endpoint, resp.StatusCode)
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if !retryable || attempt == c.maxAttempts {
			break
		}
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		if err := sleepContext(ctx, c.backoff(attempt, retryAfter)); err != nil {
			return nil, err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("GET %s: request failed", endpoint)
	}
	return nil, lastErr
}

func (c *Client) waitDelay(ctx context.Context) error {
	if c.delay <= 0 {
		return nil
	}
	c.mu.Lock()
	wait := time.Until(c.lastRequest.Add(c.delay))
	c.mu.Unlock()
	if wait > 0 {
		if err := sleepContext(ctx, wait); err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.lastRequest = time.Now()
	c.mu.Unlock()
	return nil
}

func (c *Client) backoff(attempt int, retryAfter time.Duration) time.Duration {
	wait := c.retryBase
	for i := 1; i < attempt; i++ {
		wait *= 2
		if wait >= maxRetryWait {
			wait = maxRetryWait
			break
		}
	}
	if retryAfter > wait {
		wait = retryAfter
	}
	if wait > maxRetryWait {
		wait = maxRetryWait
	}
	return wait
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if d := time.Until(when); d > 0 {
			return d
		}
	}
	return 0
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
