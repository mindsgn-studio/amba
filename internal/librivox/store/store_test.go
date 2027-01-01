package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mindsgn-studio/amba/internal/librivox"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "librivox.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func sampleListing() librivox.ListingItem {
	return librivox.ListingItem{
		URL:           "https://librivox.org/the-youngest-girl-in-the-fifth-by-angela-brazil/",
		Slug:          "the-youngest-girl-in-the-fifth-by-angela-brazil",
		Title:         "The Youngest Girl in the Fifth",
		Authors:       []librivox.Author{{Name: "Angela Brazil", URL: "https://librivox.org/author/2580", Dates: "1868 - 1947"}},
		Completion:    "Complete",
		RecordingType: "Solo",
		Language:      "English",
		CoverURL:      "https://example.test/cover.jpg",
		ZipURL:        "https://archive.org/compress/the-youngest.zip",
		ZipSize:       "265MB",
	}
}

func sampleBook() librivox.Book {
	return librivox.Book{
		URL:                "https://librivox.org/the-youngest-girl-in-the-fifth-by-angela-brazil/",
		Slug:               "the-youngest-girl-in-the-fifth-by-angela-brazil",
		Title:              "The Youngest Girl in the Fifth",
		Authors:            []librivox.Author{{Name: "Angela Brazil", URL: "https://librivox.org/author/2580", Dates: "1868 - 1947"}},
		Description:        "A lovely story.",
		DescriptionHTML:    "<p>A lovely story.</p>",
		Genres:             []string{"School", "General Fiction"},
		Language:           "English",
		Keywords:           []librivox.Keyword{{Name: "Friendship", URL: "https://librivox.org/keywords/2113", Count: 92}, {Name: "girls' school", Count: 1}},
		CoverURL:           "https://example.test/cover.jpg",
		CoverArtURL:        "https://example.test/art.jpg",
		CoverPDFURL:        "https://example.test/case.pdf",
		RunningTime:        "09:24:38",
		RunningTimeSeconds: 33878,
		ZipSize:            "265MB",
		CatalogDate:        "2026-11-30",
		Credits: []librivox.Credit{
			{Role: "reader", Name: "VORich24", URL: "https://librivox.org/reader/19656"},
			{Role: "book_coordinator", Name: "VORich24", URL: "https://librivox.org/reader/19656"},
			{Role: "meta_coordinator", Name: "Rapunzelina", URL: "https://librivox.org/reader/6924"},
			{Role: "proof_listener", Name: "Rapunzelina", URL: "https://librivox.org/reader/6924"},
		},
		Links: []librivox.Link{
			{Kind: "zip", Label: "Whole book (zip file)", URL: "https://archive.org/compress/the-youngest.zip"},
			{Kind: "rss", Label: "RSS Feed", URL: "https://librivox.org/rss/22863"},
			{Kind: "archive", Label: "Internet Archive Page", URL: "https://archive.org/details/youngestgirlinthefifth_2611_librivox"},
			{Kind: "m4b", Label: "M4B Audiobook 01-13 (141MB)", URL: "https://archive.org/download/one.m4b"},
		},
		Chapters: []librivox.Chapter{
			{
				Section: 1, SectionLabel: "01", Title: "An Unexpected Remove",
				MP3URL: "https://archive.org/download/one_128kb.mp3", MP3_64KBURL: "https://archive.org/download/one_64kb.mp3",
				Duration: "00:18:41", DurationSeconds: 1121,
				ReaderName: "VORich24", ReaderURL: "https://librivox.org/reader/19656",
			},
			{
				Section: 2, SectionLabel: "02", Title: "The Gascoyne Girls",
				MP3URL: "https://archive.org/download/two_128kb.mp3", MP3_64KBURL: "https://archive.org/download/two_64kb.mp3",
				Duration: "00:21:26", DurationSeconds: 1286,
				ReaderName: "VORich24", ReaderURL: "https://librivox.org/reader/19656",
			},
		},
	}
}

func TestStoreListingAndDetail(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	recorded, err := s.PageRecorded(ctx, 1)
	if err != nil || recorded {
		t.Fatalf("PageRecorded before = %v, %v", recorded, err)
	}
	if err := s.UpsertListing(ctx, 1, 0, sampleListing()); err != nil {
		t.Fatalf("UpsertListing: %v", err)
	}
	if err := s.RecordPage(ctx, 1, 1); err != nil {
		t.Fatalf("RecordPage: %v", err)
	}
	recorded, err = s.PageRecorded(ctx, 1)
	if err != nil || !recorded {
		t.Fatalf("PageRecorded after = %v, %v", recorded, err)
	}

	pending, err := s.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatalf("PendingBookURLs: %v", err)
	}
	if len(pending) != 1 || pending[0] != sampleListing().URL {
		t.Fatalf("pending = %v", pending)
	}

	// Listing a second time must not duplicate the book or its author.
	if err := s.UpsertListing(ctx, 1, 0, sampleListing()); err != nil {
		t.Fatalf("UpsertListing again: %v", err)
	}

	if err := s.SaveBookDetail(ctx, sampleBook()); err != nil {
		t.Fatalf("SaveBookDetail: %v", err)
	}

	pending, err = s.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatalf("PendingBookURLs: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("pending after detail = %v, want none", pending)
	}
	all, err := s.PendingBookURLs(ctx, 1, true)
	if err != nil {
		t.Fatalf("PendingBookURLs include detailed: %v", err)
	}
	if len(all) != 1 {
		t.Errorf("all pending = %v, want 1", all)
	}

	var title, description, language, completion, recordingType, coverURL, coverArtURL, coverPDFURL, runningTime, catalogDate, zipSize string
	var runningSeconds int
	var detailScrapedAt *string
	err = s.db.QueryRowContext(ctx, `
		SELECT title, description, language, completion, recording_type,
		       cover_url, cover_art_url, cover_pdf_url, running_time,
		       running_time_seconds, catalog_date, zip_size, detail_scraped_at
		FROM books WHERE url = ?`, sampleListing().URL).
		Scan(&title, &description, &language, &completion, &recordingType,
			&coverURL, &coverArtURL, &coverPDFURL, &runningTime,
			&runningSeconds, &catalogDate, &zipSize, &detailScrapedAt)
	if err != nil {
		t.Fatalf("query book: %v", err)
	}
	if title != "The Youngest Girl in the Fifth" || description != "A lovely story." || language != "English" {
		t.Errorf("book fields = %q %q %q", title, description, language)
	}
	if completion != "Complete" || recordingType != "Solo" {
		t.Errorf("listing meta lost = %q %q", completion, recordingType)
	}
	if coverURL != "https://example.test/cover.jpg" || coverArtURL != "https://example.test/art.jpg" || coverPDFURL != "https://example.test/case.pdf" {
		t.Errorf("cover fields = %q %q %q", coverURL, coverArtURL, coverPDFURL)
	}
	if runningTime != "09:24:38" || runningSeconds != 33878 || catalogDate != "2026-11-30" || zipSize != "265MB" {
		t.Errorf("production fields = %q %d %q %q", runningTime, runningSeconds, catalogDate, zipSize)
	}
	if detailScrapedAt == nil || *detailScrapedAt == "" {
		t.Error("detail_scraped_at is empty")
	}

	counts, err := s.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if counts.Pages != 1 || counts.Books != 1 || counts.DetailedBooks != 1 {
		t.Errorf("book counts = %+v", counts)
	}
	if counts.Authors != 1 || counts.Genres != 2 || counts.Keywords != 2 {
		t.Errorf("lookup counts = %+v", counts)
	}
	if counts.Readers != 2 || counts.Credits != 4 {
		t.Errorf("people counts = %+v", counts)
	}
	if counts.Chapters != 2 || counts.Links != 4 {
		t.Errorf("content counts = %+v", counts)
	}

	var chapterTitle, mp3URL, readerName string
	var section int
	if err := s.db.QueryRowContext(ctx, `
		SELECT section, title, mp3_url, reader_name FROM chapters
		WHERE book_id = (SELECT id FROM books WHERE url = ?) ORDER BY section LIMIT 1`, sampleListing().URL).
		Scan(&section, &chapterTitle, &mp3URL, &readerName); err != nil {
		t.Fatalf("query chapter: %v", err)
	}
	if section != 1 || chapterTitle != "An Unexpected Remove" || mp3URL != "https://archive.org/download/one_128kb.mp3" || readerName != "VORich24" {
		t.Errorf("chapter = %d %q %q %q", section, chapterTitle, mp3URL, readerName)
	}

	var keywordCount int
	if err := s.db.QueryRowContext(ctx, `
		SELECT bk.count FROM book_keywords bk
		JOIN keywords k ON k.id = bk.keyword_id
		WHERE k.name = 'Friendship'`).Scan(&keywordCount); err != nil {
		t.Fatalf("query keyword count: %v", err)
	}
	if keywordCount != 92 {
		t.Errorf("keyword count = %d", keywordCount)
	}
}

func TestStoreSaveDetailIsIdempotentAndKeepsListing(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	if err := s.UpsertListing(ctx, 1, 0, sampleListing()); err != nil {
		t.Fatalf("UpsertListing: %v", err)
	}
	book := sampleBook()
	if err := s.SaveBookDetail(ctx, book); err != nil {
		t.Fatalf("SaveBookDetail: %v", err)
	}

	// Re-scraping the listing must keep detail data intact.
	if err := s.UpsertListing(ctx, 1, 0, sampleListing()); err != nil {
		t.Fatalf("UpsertListing again: %v", err)
	}
	var description string
	if err := s.db.QueryRowContext(ctx, `SELECT description FROM books WHERE url = ?`, book.URL).Scan(&description); err != nil {
		t.Fatalf("query description: %v", err)
	}
	if description != "A lovely story." {
		t.Errorf("description after listing refresh = %q", description)
	}

	// Re-scraping the detail page replaces chapters and links instead of
	// adding duplicates.
	book.Chapters = book.Chapters[:1]
	book.Links = book.Links[:1]
	book.Title = "Updated Title"
	if err := s.SaveBookDetail(ctx, book); err != nil {
		t.Fatalf("SaveBookDetail again: %v", err)
	}
	counts, err := s.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts: %v", err)
	}
	if counts.Books != 1 || counts.Chapters != 1 || counts.Links != 1 || counts.Authors != 1 || counts.Genres != 2 || counts.Keywords != 2 || counts.Credits != 4 || counts.Readers != 2 {
		t.Errorf("counts after second detail save = %+v", counts)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT title FROM books WHERE url = ?`, book.URL).Scan(&description); err != nil {
		t.Fatalf("query title: %v", err)
	}
	if description != "Updated Title" {
		t.Errorf("title = %q", description)
	}
}

func TestStorePendingOrderAndPageFilter(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	mk := func(slug string) librivox.ListingItem {
		return librivox.ListingItem{URL: "https://librivox.org/" + slug + "/", Slug: slug, Title: slug}
	}
	if err := s.UpsertListing(ctx, 1, 1, mk("second")); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertListing(ctx, 1, 0, mk("first")); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertListing(ctx, 2, 0, mk("other-page")); err != nil {
		t.Fatal(err)
	}
	pending, err := s.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0] != "https://librivox.org/first/" || pending[1] != "https://librivox.org/second/" {
		t.Errorf("pending = %v", pending)
	}

	if err := s.SaveBookDetail(ctx, librivox.Book{URL: "https://librivox.org/first/", Slug: "first", Title: "First"}); err != nil {
		t.Fatal(err)
	}
	pending, err = s.PendingBookURLs(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0] != "https://librivox.org/second/" {
		t.Errorf("pending after detail = %v", pending)
	}
}
