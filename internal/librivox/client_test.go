package librivox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientListingPage(t *testing.T) {
	fixture := readFixture(t, "search_page1.json")
	var gotPath, gotQuery, gotHeader, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotHeader = r.Header.Get("X-Requested-With")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{BaseURL: srv.URL, Delay: 0, MaxAttempts: 1})
	page, err := client.ListingPage(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListingPage: %v", err)
	}
	if gotPath != "/search/get_results" {
		t.Errorf("path = %q", gotPath)
	}
	for _, want := range []string{
		"primary_key=0",
		"search_category=title",
		"search_page=1",
		"search_order=catalog_date",
		"project_type=either",
	} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
	if gotHeader != "XMLHttpRequest" {
		t.Errorf("X-Requested-With = %q", gotHeader)
	}
	if gotUA == "" {
		t.Error("User-Agent is empty")
	}
	if page.TotalPages != 881 || len(page.Items) != 25 {
		t.Errorf("page = %+v", page)
	}
}

func TestClientRetriesServerErrors(t *testing.T) {
	fixture := readFixture(t, "book_youngest.html")
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{
		BaseURL:     srv.URL,
		Delay:       0,
		MaxAttempts: 3,
		RetryBase:   time.Millisecond,
	})
	book, err := client.BookPage(context.Background(), srv.URL+"/the-youngest-girl-in-the-fifth-by-angela-brazil/")
	if err != nil {
		t.Fatalf("BookPage: %v", err)
	}
	if attempts.Load() != 3 {
		t.Errorf("attempts = %d, want 3", attempts.Load())
	}
	if book.Title != "The Youngest Girl in the Fifth" {
		t.Errorf("title = %q", book.Title)
	}
	if book.URL != srv.URL+"/the-youngest-girl-in-the-fifth-by-angela-brazil/" {
		t.Errorf("book URL = %q", book.URL)
	}
	if book.Slug != "the-youngest-girl-in-the-fifth-by-angela-brazil" {
		t.Errorf("slug = %q", book.Slug)
	}
}

func TestClientBookPageHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{BaseURL: srv.URL, Delay: 0, MaxAttempts: 1})
	if _, err := client.BookPage(context.Background(), srv.URL+"/missing/"); err == nil {
		t.Fatal("expected an error for HTTP 404")
	}
}
