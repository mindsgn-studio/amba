package librivox_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mindsgn-studio/amba/internal/librivox"
	"github.com/mindsgn-studio/amba/internal/librivox/store"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func listingItemHTML(bookURL, title, author, authorURL, meta string) string {
	return fmt.Sprintf(`<li class="catalog-result">
	<a href="%s" class="book-cover"><img src="https://example.test/cover.jpg" alt="book-cover-65x65" /></a>
	<div class="result-data">
		<h3><a href="%s">%s</a></h3>
		<p class="book-author"><a href="%s">%s</a></p>
		<p class="book-meta">%s</p>
	</div>
	<div class="download-btn">
		<a href="https://archive.org/compress/book.zip">Download</a>
		<span>10MB</span>
	</div>
</li>`, bookURL, bookURL, title, authorURL, author, meta)
}

func paginationHTML(total int) string {
	var b strings.Builder
	for p := 1; p <= total; p++ {
		fmt.Fprintf(&b, `<a class="page-number" data-page_number="%d" href="#">%d</a>`, p, p)
	}
	return b.String()
}

func writeListingJSON(w http.ResponseWriter, page, totalPages int, items ...string) {
	resp := map[string]any{
		"input":      map[string]string{"search_page": strconv.Itoa(page)},
		"results":    strings.Join(items, "\n"),
		"pagination": paginationHTML(totalPages),
		"status":     "SUCCESS",
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

type testServer struct {
	*httptest.Server
	failSearchPage int
	failBook       string
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	ts := &testServer{}
	bookFiles := map[string]string{
		"/book/youngest/":   "book_youngest.html",
		"/book/dramatic/":   "book_dramatic.html",
		"/book/transition/": "book_transition.html",
	}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search/get_results":
			page, _ := strconv.Atoi(r.URL.Query().Get("search_page"))
			if ts.failSearchPage != 0 && page == ts.failSearchPage {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			switch page {
			case 1:
				writeListingJSON(w, 1, 2,
					listingItemHTML(ts.URL+"/book/youngest/", "Youngest", "Angela Brazil", "https://librivox.org/author/2580", "Complete | Solo | English"),
					listingItemHTML(ts.URL+"/book/dramatic/", "Jekyll", "George Fish", "https://librivox.org/author/19753", "Complete | Dramatic | English"),
				)
			case 2:
				writeListingJSON(w, 2, 2,
					listingItemHTML(ts.URL+"/book/transition/", "Transition", "Emma Francis Brooke", "https://librivox.org/author/13344", "Complete | Solo | English"),
				)
			default:
				writeListingJSON(w, page, 2)
			}
		case bookFiles[r.URL.Path] != "":
			if ts.failBook == r.URL.Path {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(fixture(t, bookFiles[r.URL.Path]))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Server.Close)
	return ts
}

func newTestScraper(t *testing.T, baseURL string, st librivox.Store) *librivox.Scraper {
	t.Helper()
	client := librivox.NewClient(librivox.ClientOptions{
		BaseURL:     baseURL,
		Delay:       0,
		MaxAttempts: 1,
		RetryBase:   time.Millisecond,
	})
	return &librivox.Scraper{
		Client: client,
		Store:  st,
		Logf:   t.Logf,
	}
}

func TestScraperRun(t *testing.T) {
	ctx := context.Background()
	ts := newTestServer(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "librivox.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	scraper := newTestScraper(t, ts.URL, st)
	stats, err := scraper.Run(ctx, librivox.RunOptions{From: 1})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.PagesFetched != 2 || stats.PagesSkipped != 0 || stats.BooksListed != 3 || stats.DetailsFetched != 3 || stats.FailedPages != 0 || stats.FailedBooks != 0 {
		t.Errorf("stats = %+v", stats)
	}

	counts, err := st.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	want := store.Counts{
		Pages: 2, Books: 3, DetailedBooks: 3,
		Authors: 4, Genres: 3, Keywords: 10,
		Readers: 8, Credits: 12, Chapters: 51, Links: 25,
	}
	if counts != want {
		t.Errorf("counts = %+v, want %+v", counts, want)
	}

	recorded, err := st.PageRecorded(ctx, 1)
	if err != nil || !recorded {
		t.Errorf("PageRecorded(1) = %v, %v", recorded, err)
	}
	recorded, err = st.PageRecorded(ctx, 2)
	if err != nil || !recorded {
		t.Errorf("PageRecorded(2) = %v, %v", recorded, err)
	}
}

func TestScraperRunResumesAndRefreshes(t *testing.T) {
	ctx := context.Background()
	ts := newTestServer(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "librivox.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	scraper := newTestScraper(t, ts.URL, st)

	if _, err := scraper.Run(ctx, librivox.RunOptions{From: 1}); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	// A second run skips completed pages and already detailed books.
	stats, err := scraper.Run(ctx, librivox.RunOptions{From: 1, To: 2})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if stats.PagesFetched != 0 || stats.PagesSkipped != 2 || stats.BooksListed != 0 || stats.DetailsFetched != 0 {
		t.Errorf("resume stats = %+v", stats)
	}

	// Refresh fetches everything again without duplicating rows.
	scraper.Refresh = true
	stats, err = scraper.Run(ctx, librivox.RunOptions{From: 1, To: 2})
	if err != nil {
		t.Fatalf("refresh Run: %v", err)
	}
	if stats.PagesFetched != 2 || stats.PagesSkipped != 0 || stats.BooksListed != 3 || stats.DetailsFetched != 3 {
		t.Errorf("refresh stats = %+v", stats)
	}
	counts, err := st.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if counts.Books != 3 || counts.Chapters != 51 || counts.Links != 25 || counts.Authors != 4 {
		t.Errorf("counts after refresh = %+v", counts)
	}
}

func TestScraperRunLimit(t *testing.T) {
	ctx := context.Background()
	ts := newTestServer(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "librivox.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	scraper := newTestScraper(t, ts.URL, st)
	scraper.Limit = 1

	stats, err := scraper.Run(ctx, librivox.RunOptions{From: 1, To: 2})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.PagesFetched != 1 || stats.BooksListed != 2 || stats.DetailsFetched != 1 {
		t.Errorf("stats = %+v", stats)
	}
	pending, err := st.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatalf("PendingBookURLs: %v", err)
	}
	if len(pending) != 1 {
		t.Errorf("pending = %v, want 1 book", pending)
	}
}

func TestScraperContinuesAfterBookAndPageErrors(t *testing.T) {
	ctx := context.Background()
	ts := newTestServer(t)
	ts.failBook = "/book/youngest/"
	st, err := store.Open(filepath.Join(t.TempDir(), "librivox.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	scraper := newTestScraper(t, ts.URL, st)

	stats, err := scraper.Run(ctx, librivox.RunOptions{From: 1, To: 2})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.FailedBooks != 1 || stats.DetailsFetched != 2 || stats.FailedPages != 0 {
		t.Errorf("stats = %+v", stats)
	}
	pending, err := st.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatalf("PendingBookURLs: %v", err)
	}
	if len(pending) != 1 || pending[0] != ts.URL+"/book/youngest/" {
		t.Errorf("pending = %v", pending)
	}

	// A failing listing page is reported but does not stop other pages.
	ts.failBook = ""
	ts.failSearchPage = 1
	st2, err := store.Open(filepath.Join(t.TempDir(), "other.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st2.Close()
	scraper2 := newTestScraper(t, ts.URL, st2)
	stats, err = scraper2.Run(ctx, librivox.RunOptions{From: 1, To: 2})
	if err != nil {
		t.Fatalf("Run with failed page: %v", err)
	}
	if stats.FailedPages != 1 || stats.DetailsFetched != 1 || stats.BooksListed != 1 {
		t.Errorf("stats with failed page = %+v", stats)
	}
}
