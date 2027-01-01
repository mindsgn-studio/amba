// Package librivox scrapes the LibriVox catalog: search result pages and
// individual book pages. It does not download audio files.
package librivox

// Link kinds stored in the book_links table.
const (
	LinkArchive    = "archive"
	LinkOnlineText = "online_text"
	LinkWikipedia  = "wikipedia"
	LinkM4B        = "m4b"
	LinkZip        = "zip"
	LinkRSS        = "rss"
	LinkTorrent    = "torrent"
	LinkItunes     = "itunes"
	LinkOther      = "other"
)

// Production credit roles stored in the book_credits table.
const (
	RoleReader          = "reader"
	RoleBookCoordinator = "book_coordinator"
	RoleMetaCoordinator = "meta_coordinator"
	RoleProofListener   = "proof_listener"
)

// Author is a book author with an optional LibriVox author page and life dates.
type Author struct {
	Name  string
	URL   string
	Dates string
}

// Keyword is a catalog keyword with an optional page URL and book count.
type Keyword struct {
	Name  string
	URL   string
	Count int
}

// Credit is a production role held by a reader or volunteer.
type Credit struct {
	Role string
	Name string
	URL  string
}

// Link is an external or download link for a book. Audio files are never
// fetched by the scraper; only their URLs are stored.
type Link struct {
	Kind  string
	Label string
	URL   string
}

// Chapter is one audio section of a book. The audio URLs are saved as data.
type Chapter struct {
	Section         int
	SectionLabel    string
	Title           string
	MP3URL          string
	MP3_64KBURL     string
	Duration        string
	DurationSeconds int
	ReaderName      string
	ReaderURL       string
}

// ListingItem is one book card from a search results page.
type ListingItem struct {
	URL           string
	Slug          string
	Title         string
	Authors       []Author
	Completion    string
	RecordingType string
	Language      string
	CoverURL      string
	ZipURL        string
	ZipSize       string
}

// ListingPage is one parsed search results page.
type ListingPage struct {
	Page       int
	TotalPages int
	Items      []ListingItem
}

// Book is a parsed book detail page.
type Book struct {
	URL                string
	Slug               string
	Title              string
	Authors            []Author
	Description        string
	DescriptionHTML    string
	Genres             []string
	Language           string
	Keywords           []Keyword
	CoverURL           string
	CoverArtURL        string
	CoverPDFURL        string
	RunningTime        string
	RunningTimeSeconds int
	ZipSize            string
	CatalogDate        string
	Credits            []Credit
	Links              []Link
	Chapters           []Chapter
}
