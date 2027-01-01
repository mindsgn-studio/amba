package librivox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func findLink(links []Link, kind string) []Link {
	var out []Link
	for _, l := range links {
		if l.Kind == kind {
			out = append(out, l)
		}
	}
	return out
}

func findCredit(credits []Credit, role string) []Credit {
	var out []Credit
	for _, c := range credits {
		if c.Role == role {
			out = append(out, c)
		}
	}
	return out
}

func TestParseSearchResponse(t *testing.T) {
	data := readFixture(t, "search_page1.json")

	page, err := ParseSearchResponse(data)
	if err != nil {
		t.Fatalf("ParseSearchResponse: %v", err)
	}
	if page.Page != 1 {
		t.Errorf("page = %d, want 1", page.Page)
	}
	if page.TotalPages != 881 {
		t.Errorf("total pages = %d, want 881", page.TotalPages)
	}
	if len(page.Items) != 25 {
		t.Fatalf("items = %d, want 25", len(page.Items))
	}

	first := page.Items[0]
	if first.Title != "Tom Swift and His House on Wheels" {
		t.Errorf("title = %q", first.Title)
	}
	if first.URL != "https://librivox.org/tom-swift-and-his-house-on-wheels-by-victor-appleton/" {
		t.Errorf("url = %q", first.URL)
	}
	if first.Slug != "tom-swift-and-his-house-on-wheels-by-victor-appleton" {
		t.Errorf("slug = %q", first.Slug)
	}
	if first.Completion != "Complete" || first.RecordingType != "Solo" || first.Language != "English" {
		t.Errorf("meta = %q | %q | %q", first.Completion, first.RecordingType, first.Language)
	}
	if first.CoverURL != "https://librivox.org/images/book-cover-default-65x65.gif" {
		t.Errorf("cover = %q", first.CoverURL)
	}
	if first.ZipURL != "https://archive.org/compress/tomswiftandhishouseonwheels_2612_librivox/formats=64KBPS MP3&file=/tomswiftandhishouseonwheels_2612_librivox.zip" {
		t.Errorf("zip = %q", first.ZipURL)
	}
	if first.ZipSize != "118MB" {
		t.Errorf("zip size = %q", first.ZipSize)
	}
	if len(first.Authors) != 1 {
		t.Fatalf("authors = %d, want 1", len(first.Authors))
	}
	if first.Authors[0].Name != "Victor Appleton" || first.Authors[0].URL != "https://librivox.org/author/972" {
		t.Errorf("author = %+v", first.Authors[0])
	}
}

func TestParseSearchResponseRejectsBadInput(t *testing.T) {
	if _, err := ParseSearchResponse([]byte("not json")); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
	if _, err := ParseSearchResponse([]byte(`{"status":"FAIL"}`)); err == nil {
		t.Fatal("expected an error for a failed status")
	}
}

func TestParseBookPageYoungest(t *testing.T) {
	data := readFixture(t, "book_youngest.html")

	book, err := ParseBookPage(data)
	if err != nil {
		t.Fatalf("ParseBookPage: %v", err)
	}
	if book.Title != "The Youngest Girl in the Fifth" {
		t.Errorf("title = %q", book.Title)
	}
	if book.Language != "English" {
		t.Errorf("language = %q", book.Language)
	}
	if len(book.Authors) != 1 {
		t.Fatalf("authors = %d, want 1", len(book.Authors))
	}
	a := book.Authors[0]
	if a.Name != "Angela Brazil" || a.URL != "https://librivox.org/author/2580" || a.Dates != "1868 - 1947" {
		t.Errorf("author = %+v", a)
	}
	if !strings.Contains(book.Description, "A lovely story of a young girl") {
		t.Errorf("description = %q", book.Description)
	}
	if len(book.Genres) != 1 || book.Genres[0] != "School" {
		t.Errorf("genres = %v", book.Genres)
	}
	if len(book.Keywords) != 3 {
		t.Fatalf("keywords = %d, want 3: %+v", len(book.Keywords), book.Keywords)
	}
	if k := book.Keywords[0]; k.Name != "Friendship" || k.URL != "https://librivox.org/keywords/2113" || k.Count != 92 {
		t.Errorf("keyword 0 = %+v", k)
	}
	if k := book.Keywords[1]; k.Name != "maturing" || k.URL != "https://librivox.org/keywords/16491" || k.Count != 4 {
		t.Errorf("keyword 1 = %+v", k)
	}
	if k := book.Keywords[2]; k.Name != "girls' school" || k.URL != "" || k.Count != 1 {
		t.Errorf("keyword 2 = %+v", k)
	}
	if book.RunningTime != "09:24:38" || book.RunningTimeSeconds != 33878 {
		t.Errorf("running time = %q (%d)", book.RunningTime, book.RunningTimeSeconds)
	}
	if book.ZipSize != "265MB" {
		t.Errorf("zip size = %q", book.ZipSize)
	}
	if book.CatalogDate != "2026-11-30" {
		t.Errorf("catalog date = %q", book.CatalogDate)
	}
	if book.CoverURL != "https://archive.org/download/youngestgirlinthefifth_2611_librivox/youngestgirlfifth_2612.jpg" {
		t.Errorf("cover = %q", book.CoverURL)
	}
	if book.CoverArtURL != book.CoverURL {
		t.Errorf("cover art = %q", book.CoverArtURL)
	}
	if book.CoverPDFURL != "https://archive.org/download/youngestgirlinthefifth_2611_librivox/youngestgirlfifth_2612.pdf" {
		t.Errorf("cover pdf = %q", book.CoverPDFURL)
	}

	if got := findCredit(book.Credits, "reader"); len(got) != 1 || got[0].Name != "VORich24" || got[0].URL != "https://librivox.org/reader/19656" {
		t.Errorf("readers = %+v", got)
	}
	if got := findCredit(book.Credits, "book_coordinator"); len(got) != 1 || got[0].Name != "VORich24" {
		t.Errorf("book coordinator = %+v", got)
	}
	if got := findCredit(book.Credits, "meta_coordinator"); len(got) != 1 || got[0].Name != "Rapunzelina" || got[0].URL != "https://librivox.org/reader/6924" {
		t.Errorf("meta coordinator = %+v", got)
	}
	if got := findCredit(book.Credits, "proof_listener"); len(got) != 1 || got[0].Name != "Rapunzelina" {
		t.Errorf("proof listener = %+v", got)
	}

	if got := findLink(book.Links, "zip"); len(got) != 1 || !strings.Contains(got[0].URL, "youngestgirlinthefifth_2611_librivox") {
		t.Errorf("zip links = %+v", got)
	}
	if got := findLink(book.Links, "rss"); len(got) != 1 || got[0].URL != "https://librivox.org/rss/22863" {
		t.Errorf("rss links = %+v", got)
	}
	if got := findLink(book.Links, "itunes"); len(got) != 1 || got[0].URL != "itpc://librivox.org/rss/22863" {
		t.Errorf("itunes links = %+v", got)
	}
	if got := findLink(book.Links, "torrent"); len(got) != 1 || !strings.HasSuffix(got[0].URL, "_archive.torrent") {
		t.Errorf("torrent links = %+v", got)
	}
	if got := findLink(book.Links, "archive"); len(got) != 1 || got[0].URL != "https://archive.org/details/youngestgirlinthefifth_2611_librivox" {
		t.Errorf("archive links = %+v", got)
	}
	if got := findLink(book.Links, "online_text"); len(got) != 1 || got[0].URL != "https://gutenberg.org/ebooks/21687" {
		t.Errorf("online text links = %+v", got)
	}
	if got := findLink(book.Links, "wikipedia"); len(got) != 1 || got[0].URL != "http://en.wikipedia.org/wiki/Angela_Brazil" {
		t.Errorf("wikipedia links = %+v", got)
	}
	if got := findLink(book.Links, "m4b"); len(got) != 2 {
		t.Errorf("m4b links = %+v", got)
	}

	if len(book.Chapters) != 24 {
		t.Fatalf("chapters = %d, want 24", len(book.Chapters))
	}
	ch := book.Chapters[0]
	if ch.Section != 1 || ch.SectionLabel != "01" {
		t.Errorf("section = %d (%q)", ch.Section, ch.SectionLabel)
	}
	if ch.Title != "An Unexpected Remove" {
		t.Errorf("chapter title = %q", ch.Title)
	}
	if ch.MP3URL != "https://www.archive.org/download/youngestgirlinthefifth_2611_librivox/youngestgirlinthefifth_01_brazil_128kb.mp3" {
		t.Errorf("mp3 = %q", ch.MP3URL)
	}
	if ch.MP3_64KBURL != "https://www.archive.org/download/youngestgirlinthefifth_2611_librivox/youngestgirlinthefifth_01_brazil_64kb.mp3" {
		t.Errorf("mp3 64kb = %q", ch.MP3_64KBURL)
	}
	if ch.Duration != "00:18:41" || ch.DurationSeconds != 1121 {
		t.Errorf("duration = %q (%d)", ch.Duration, ch.DurationSeconds)
	}
	if ch.ReaderName != "VORich24" || ch.ReaderURL != "https://librivox.org/reader/19656" {
		t.Errorf("chapter reader = %q <%q>", ch.ReaderName, ch.ReaderURL)
	}
	if last := book.Chapters[23]; last.Section != 24 {
		t.Errorf("last section = %d, want 24", last.Section)
	}
}

func TestParseBookPageDramatic(t *testing.T) {
	data := readFixture(t, "book_dramatic.html")

	book, err := ParseBookPage(data)
	if err != nil {
		t.Fatalf("ParseBookPage: %v", err)
	}
	if book.Title != "Dr. Jekyll and Mr. Hyde, Or a Mis-Spent Life" {
		t.Errorf("title = %q", book.Title)
	}
	if len(book.Authors) != 2 {
		t.Fatalf("authors = %d, want 2: %+v", len(book.Authors), book.Authors)
	}
	if book.Authors[0].Name != "George Fish" || book.Authors[0].Dates != "1862 - 1949" {
		t.Errorf("author 0 = %+v", book.Authors[0])
	}
	if book.Authors[1].Name != "Luella Forepaugh" || book.Authors[1].Dates != "1857 - 1959" {
		t.Errorf("author 1 = %+v", book.Authors[1])
	}
	if len(book.Genres) != 1 || book.Genres[0] != "Drama" {
		t.Errorf("genres = %v", book.Genres)
	}
	if !strings.Contains(book.Description, "Cast list:") || !strings.Contains(book.Description, "\n") {
		t.Errorf("description lost line breaks: %q", book.Description)
	}
	if !strings.Contains(book.DescriptionHTML, "<a href=\"https://librivox.org/reader/6754\">ToddHW</a>") {
		t.Errorf("description HTML = %q", book.DescriptionHTML)
	}
	if len(book.Keywords) != 5 {
		t.Errorf("keywords = %d, want 5: %+v", len(book.Keywords), book.Keywords)
	}
	if book.CoverURL != "https://librivox.org/images/book-cover-150x150.gif" {
		t.Errorf("cover = %q", book.CoverURL)
	}
	if book.CoverArtURL != "" || book.CoverPDFURL != "" {
		t.Errorf("cover art/pdf = %q / %q", book.CoverArtURL, book.CoverPDFURL)
	}
	if got := findCredit(book.Credits, "reader"); len(got) != 1 || got[0].Name != "LibriVox Volunteers" || got[0].URL != "" {
		t.Errorf("readers = %+v", got)
	}
	if got := findLink(book.Links, "m4b"); len(got) != 0 {
		t.Errorf("m4b links = %+v", got)
	}
	if len(book.Chapters) != 4 {
		t.Fatalf("chapters = %d, want 4", len(book.Chapters))
	}
	ch := book.Chapters[0]
	if ch.Title != "Act 1" || ch.ReaderName != "Group" || ch.ReaderURL != "" {
		t.Errorf("chapter 0 = %+v", ch)
	}
}

func TestParseBookPageTransition(t *testing.T) {
	data := readFixture(t, "book_transition.html")

	book, err := ParseBookPage(data)
	if err != nil {
		t.Fatalf("ParseBookPage: %v", err)
	}
	if len(book.Authors) != 1 || book.Authors[0].Name != "Emma Francis Brooke" || book.Authors[0].Dates != "1844 - 1926" {
		t.Errorf("authors = %+v", book.Authors)
	}
	if len(book.Genres) != 1 || book.Genres[0] != "General Fiction" {
		t.Errorf("genres = %v", book.Genres)
	}
	if len(book.Keywords) != 2 {
		t.Errorf("keywords = %d, want 2: %+v", len(book.Keywords), book.Keywords)
	}
	if got := findLink(book.Links, "wikipedia"); len(got) != 1 || got[0].URL != "https://en.wikipedia.org/wiki/Emma_Brooke" {
		t.Errorf("wikipedia links = %+v", got)
	}
	if got := findLink(book.Links, "m4b"); len(got) != 2 {
		t.Errorf("m4b links = %+v", got)
	}
	if book.CoverArtURL == "" || book.CoverPDFURL == "" {
		t.Errorf("cover art/pdf missing: %q / %q", book.CoverArtURL, book.CoverPDFURL)
	}
	if len(book.Chapters) != 23 {
		t.Errorf("chapters = %d, want 23", len(book.Chapters))
	}
	if book.Chapters[0].Title != "Chapter I" {
		t.Errorf("chapter 0 title = %q", book.Chapters[0].Title)
	}
}

func TestParseBookPageRejectsEmpty(t *testing.T) {
	if _, err := ParseBookPage([]byte("<html><body></body></html>")); err == nil {
		t.Fatal("expected an error when there is no title")
	}
}

func TestSlugFromURL(t *testing.T) {
	got := SlugFromURL("https://librivox.org/the-youngest-girl-in-the-fifth-by-angela-brazil/")
	if got != "the-youngest-girl-in-the-fifth-by-angela-brazil" {
		t.Errorf("slug = %q", got)
	}
	if got := SlugFromURL("https://librivox.org/a%20b/"); got != "a b" {
		t.Errorf("decoded slug = %q", got)
	}
}
