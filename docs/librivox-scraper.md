# LibriVox scraper

`cmd/librivox-scraper` scrapes the LibriVox title catalog into a SQLite
database. It saves metadata, page links, cover links and chapter audio URLs.
It never downloads audio files. It is separate from the Amba desktop app.

## How the site pages work

### Title listing

The browsable page `/search?...&search_category=title&search_page=N` does not
send book cards in its HTML. Its JavaScript calls:

```
GET https://librivox.org/search/get_results
    ?primary_key=0
    &search_category=title
    &sub_category=
    &search_page=N
    &search_order=catalog_date
    &project_type=either
```

The request needs `X-Requested-With: XMLHttpRequest`. Without that header the
endpoint returns an empty body. The response is JSON:

```json
{
  "input": {"search_page": "1"},
  "results": "<li class=\"catalog-result\">...</li>",
  "pagination": "<a data-page_number=\"881\">881</a>",
  "status": "SUCCESS"
}
```

Each page has 25 books. The last page number is the largest `data-page_number`
in `pagination`. At the time of writing it is 881. The scraper reads this
number at run time, so it follows the catalog if more books are added.

Each book card has the book URL, title, author link, cover URL, a meta line
(`Complete | Solo | English`) and a zip download URL with its size.

### Book page

A book page such as
`https://librivox.org/the-youngest-girl-in-the-fifth-by-angela-brazil/` has
three parts:

- Sidebar "Listen/Download": zip download, iTunes, RSS and torrent links.
- Sidebar "Production details": running time, zip size, catalog date and
  credits (readers, book coordinator, meta coordinator, proof listener).
- Sidebar "Links": Internet Archive page, online text, Wikipedia, M4B files
  and other external links.
- Main block: cover image, cover art and CD case PDF, title, author links
  with dates, description (HTML with `<br>` line breaks), genre, language,
  keywords with links and counts.
- Chapter table: section number, chapter title, 64 kbps play URL, 128 kbps
  MP3 URL, reader name and link, and duration.

## SQLite schema

`internal/librivox/store` creates these tables:

| Table | Contents |
| --- | --- |
| `search_pages` | Listing pages fetched: page number, book count, fetch time. |
| `books` | One row per book URL: title, slug, description (text and HTML), language, listing meta (`completion`, `recording_type`), running time, catalog date, cover URLs, zip size, listing position and detail fetch time. |
| `authors`, `book_authors` | Author name, LibriVox URL and dates, joined to books in order. |
| `genres`, `book_genres` | Genre names, joined to books. |
| `keywords`, `book_keywords` | Keyword name, URL and count on each book. |
| `readers`, `book_credits` | Reader/volunteer name and URL, joined to books by role (`reader`, `book_coordinator`, `meta_coordinator`, `proof_listener`). |
| `chapters` | Section number and label, title, 128 kbps MP3 URL, 64 kbps MP3 URL, duration in text and seconds, reader name and URL. |
| `book_links` | Links with a kind (`zip`, `itunes`, `rss`, `torrent`, `archive`, `online_text`, `wikipedia`, `m4b`, `other`), label, URL and order. |

Saving a book detail page replaces that book's authors, genres, keywords,
credits, links and chapters in one transaction. Re-running is safe and does
not create duplicates.

## Usage

```sh
# Discover the last page and scrape the whole catalog into librivox.db.
CGO_ENABLED=1 go run ./cmd/librivox-scraper -db librivox.db

# Scrape a page range with a polite delay.
CGO_ENABLED=1 go run ./cmd/librivox-scraper -db librivox.db -from 1 -to 10 -delay 500ms

# Fetch only the next 20 book pages that do not have detail data yet.
CGO_ENABLED=1 go run ./cmd/librivox-scraper -db librivox.db -limit 20

# Re-fetch pages and books that were saved before.
CGO_ENABLED=1 go run ./cmd/librivox-scraper -db librivox.db -refresh
```

The run is resumable: fetched listing pages are recorded in `search_pages`,
and books with `detail_scraped_at` set are skipped unless `-refresh` is used.
A failed listing page or book page is logged and counted; the run continues
with the next item.

## Tests

Tests use saved HTML and JSON fixtures and a local HTTP test server. They do
not use the network.

```sh
CGO_ENABLED=1 go test -race ./internal/librivox/...
```
