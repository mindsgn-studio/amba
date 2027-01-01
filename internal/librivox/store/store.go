// Package store saves scraped LibriVox data in a SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/mindsgn-studio/amba/internal/librivox"
)

// Store is a SQLite-backed librivox.Store.
type Store struct {
	db *sql.DB
}

// Counts is a summary of the rows saved in the database.
type Counts struct {
	Pages         int
	Books         int
	DetailedBooks int
	Authors       int
	Genres        int
	Keywords      int
	Readers       int
	Credits       int
	Chapters      int
	Links         int
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS search_pages (
		page INTEGER PRIMARY KEY,
		book_count INTEGER NOT NULL,
		fetched_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS books (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT NOT NULL UNIQUE,
		slug TEXT NOT NULL,
		title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		description_html TEXT NOT NULL DEFAULT '',
		language TEXT NOT NULL DEFAULT '',
		completion TEXT NOT NULL DEFAULT '',
		recording_type TEXT NOT NULL DEFAULT '',
		running_time TEXT NOT NULL DEFAULT '',
		running_time_seconds INTEGER NOT NULL DEFAULT 0,
		catalog_date TEXT NOT NULL DEFAULT '',
		cover_url TEXT NOT NULL DEFAULT '',
		cover_art_url TEXT NOT NULL DEFAULT '',
		cover_pdf_url TEXT NOT NULL DEFAULT '',
		zip_size TEXT NOT NULL DEFAULT '',
		listing_page INTEGER,
		listing_position INTEGER,
		listing_scraped_at TEXT,
		detail_scraped_at TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS authors (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		url TEXT UNIQUE,
		dates TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS book_authors (
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		author_id INTEGER NOT NULL REFERENCES authors(id),
		position INTEGER NOT NULL,
		PRIMARY KEY (book_id, author_id)
	)`,
	`CREATE TABLE IF NOT EXISTS genres (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE
	)`,
	`CREATE TABLE IF NOT EXISTS book_genres (
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		genre_id INTEGER NOT NULL REFERENCES genres(id),
		position INTEGER NOT NULL,
		PRIMARY KEY (book_id, genre_id)
	)`,
	`CREATE TABLE IF NOT EXISTS keywords (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		url TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS book_keywords (
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		keyword_id INTEGER NOT NULL REFERENCES keywords(id),
		count INTEGER NOT NULL DEFAULT 0,
		position INTEGER NOT NULL,
		PRIMARY KEY (book_id, keyword_id)
	)`,
	`CREATE TABLE IF NOT EXISTS readers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		url TEXT UNIQUE
	)`,
	`CREATE TABLE IF NOT EXISTS book_credits (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		role TEXT NOT NULL,
		reader_id INTEGER NOT NULL REFERENCES readers(id),
		position INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS chapters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		section INTEGER NOT NULL,
		section_label TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		mp3_url TEXT NOT NULL DEFAULT '',
		mp3_64kb_url TEXT NOT NULL DEFAULT '',
		duration TEXT NOT NULL DEFAULT '',
		duration_seconds INTEGER NOT NULL DEFAULT 0,
		reader_name TEXT NOT NULL DEFAULT '',
		reader_url TEXT NOT NULL DEFAULT '',
		UNIQUE (book_id, section)
	)`,
	`CREATE TABLE IF NOT EXISTS book_links (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		label TEXT NOT NULL DEFAULT '',
		url TEXT NOT NULL,
		position INTEGER NOT NULL,
		UNIQUE (book_id, kind, url)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_books_listing_page ON books(listing_page, listing_position)`,
	`CREATE INDEX IF NOT EXISTS idx_chapters_book ON chapters(book_id, section)`,
	`CREATE INDEX IF NOT EXISTS idx_links_book ON book_links(book_id)`,
}

// Open opens or creates the SQLite database at path and applies the schema.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("store: database path is empty")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	// One connection keeps the connection-scoped pragmas in effect.
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %s: %w", pragma, err)
		}
	}
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable WAL mode: %w", err)
	}
	for i, stmt := range schemaStatements {
		if _, err := db.Exec(stmt); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply schema statement %d: %w", i+1, err)
		}
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// RecordPage marks a listing page as fetched.
func (s *Store) RecordPage(ctx context.Context, page, count int) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO search_pages(page, book_count, fetched_at) VALUES (?, ?, ?)
		ON CONFLICT(page) DO UPDATE SET
			book_count = excluded.book_count,
			fetched_at = excluded.fetched_at`,
		page, count, nowText())
	if err != nil {
		return fmt.Errorf("record page %d: %w", page, err)
	}
	return nil
}

// PageRecorded reports whether a listing page was fetched before.
func (s *Store) PageRecorded(ctx context.Context, page int) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM search_pages WHERE page = ?`, page).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check page %d: %w", page, err)
	}
	return true, nil
}

// UpsertListing saves one book card from a listing page. It creates the book
// row on first sight and updates only listing fields on later runs, so saved
// detail data stays intact.
func (s *Store) UpsertListing(ctx context.Context, page, position int, item librivox.ListingItem) error {
	item.URL = strings.TrimSpace(item.URL)
	if item.URL == "" {
		return errors.New("listing item has no URL")
	}
	item.Title = strings.TrimSpace(item.Title)
	if item.Slug == "" {
		item.Slug = librivox.SlugFromURL(item.URL)
	}
	if item.Title == "" {
		item.Title = item.Slug
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin listing transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := nowText()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM books WHERE url = ?`, item.URL).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, execErr := tx.ExecContext(ctx, `
			INSERT INTO books(
				url, slug, title, language, completion, recording_type,
				cover_url, zip_size, listing_page, listing_position,
				listing_scraped_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.URL, item.Slug, item.Title, item.Language, item.Completion,
			item.RecordingType, item.CoverURL, item.ZipSize, page, position,
			now, now, now)
		if execErr != nil {
			return fmt.Errorf("insert book %s: %w", item.URL, execErr)
		}
		if id, err = res.LastInsertId(); err != nil {
			return fmt.Errorf("book id for %s: %w", item.URL, err)
		}
	case err != nil:
		return fmt.Errorf("find book %s: %w", item.URL, err)
	default:
		if _, err := tx.ExecContext(ctx, `
			UPDATE books SET
				slug = CASE WHEN ? <> '' THEN ? ELSE slug END,
				title = CASE WHEN ? <> '' THEN ? ELSE title END,
				language = CASE WHEN ? <> '' THEN ? ELSE language END,
				completion = ?,
				recording_type = ?,
				cover_url = CASE WHEN ? <> '' THEN ? ELSE cover_url END,
				zip_size = CASE WHEN ? <> '' THEN ? ELSE zip_size END,
				listing_page = ?,
				listing_position = ?,
				listing_scraped_at = ?,
				updated_at = ?
			WHERE id = ?`,
			item.Slug, item.Slug,
			item.Title, item.Title,
			item.Language, item.Language,
			item.Completion, item.RecordingType,
			item.CoverURL, item.CoverURL,
			item.ZipSize, item.ZipSize,
			page, position, now, now, id); err != nil {
			return fmt.Errorf("update listing book %s: %w", item.URL, err)
		}
	}

	if len(item.Authors) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM book_authors WHERE book_id = ?`, id); err != nil {
			return fmt.Errorf("clear authors for %s: %w", item.URL, err)
		}
		for index, author := range item.Authors {
			author.Name = strings.TrimSpace(author.Name)
			if author.Name == "" {
				continue
			}
			authorID, err := upsertAuthor(ctx, tx, author)
			if err != nil {
				return fmt.Errorf("save author %q: %w", author.Name, err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO book_authors(book_id, author_id, position) VALUES (?, ?, ?)
				 ON CONFLICT(book_id, author_id) DO UPDATE SET position = excluded.position`,
				id, authorID, index); err != nil {
				return fmt.Errorf("link author %q: %w", author.Name, err)
			}
		}
	}

	zipURL := strings.TrimSpace(item.ZipURL)
	if zipURL != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_links(book_id, kind, label, url, position)
			VALUES (?, ?, ?, ?, 0)
			ON CONFLICT(book_id, kind, url) DO NOTHING`,
			id, librivox.LinkZip, "Whole book (zip file)", zipURL); err != nil {
			return fmt.Errorf("save zip link for %s: %w", item.URL, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit listing book %s: %w", item.URL, err)
	}
	return nil
}

// PendingBookURLs returns the book URLs on a listing page in listing order.
// Unless includeDetailed is true, books that already have a detail page are
// left out.
func (s *Store) PendingBookURLs(ctx context.Context, page int, includeDetailed bool) ([]string, error) {
	query := `SELECT url FROM books WHERE listing_page = ?`
	if !includeDetailed {
		query += ` AND detail_scraped_at IS NULL`
	}
	query += ` ORDER BY listing_position, id`
	rows, err := s.db.QueryContext(ctx, query, page)
	if err != nil {
		return nil, fmt.Errorf("list books for page %d: %w", page, err)
	}
	defer rows.Close()

	var urls []string
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			return nil, fmt.Errorf("scan book URL: %w", err)
		}
		urls = append(urls, url)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read book URLs: %w", err)
	}
	return urls, nil
}

// SaveBookDetail saves a parsed book page. It replaces the book's authors,
// genres, keywords, credits, links and chapters in one transaction.
func (s *Store) SaveBookDetail(ctx context.Context, book librivox.Book) error {
	book.URL = strings.TrimSpace(book.URL)
	if book.URL == "" {
		return errors.New("book has no URL")
	}
	if book.Slug == "" {
		book.Slug = librivox.SlugFromURL(book.URL)
	}
	if strings.TrimSpace(book.Title) == "" {
		book.Title = book.Slug
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin book transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := nowText()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO books(url, slug, title, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(url) DO NOTHING`,
		book.URL, book.Slug, book.Title, now, now); err != nil {
		return fmt.Errorf("create book %s: %w", book.URL, err)
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM books WHERE url = ?`, book.URL).Scan(&id); err != nil {
		return fmt.Errorf("find book %s: %w", book.URL, err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE books SET
			slug = CASE WHEN ? <> '' THEN ? ELSE slug END,
			title = CASE WHEN ? <> '' THEN ? ELSE title END,
			description = ?,
			description_html = ?,
			language = CASE WHEN ? <> '' THEN ? ELSE language END,
			running_time = ?,
			running_time_seconds = ?,
			catalog_date = ?,
			cover_url = CASE WHEN ? <> '' THEN ? ELSE cover_url END,
			cover_art_url = ?,
			cover_pdf_url = ?,
			zip_size = CASE WHEN ? <> '' THEN ? ELSE zip_size END,
			detail_scraped_at = ?,
			updated_at = ?
		WHERE id = ?`,
		book.Slug, book.Slug,
		book.Title, book.Title,
		book.Description, book.DescriptionHTML,
		book.Language, book.Language,
		book.RunningTime, book.RunningTimeSeconds, book.CatalogDate,
		book.CoverURL, book.CoverURL,
		book.CoverArtURL, book.CoverPDFURL,
		book.ZipSize, book.ZipSize,
		now, now, id); err != nil {
		return fmt.Errorf("update book %s: %w", book.URL, err)
	}

	for _, table := range []string{"book_authors", "book_genres", "book_keywords", "book_credits", "book_links", "chapters"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE book_id = ?`, id); err != nil {
			return fmt.Errorf("clear %s for %s: %w", table, book.URL, err)
		}
	}

	for index, author := range book.Authors {
		author.Name = strings.TrimSpace(author.Name)
		if author.Name == "" {
			continue
		}
		authorID, err := upsertAuthor(ctx, tx, author)
		if err != nil {
			return fmt.Errorf("save author %q: %w", author.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_authors(book_id, author_id, position) VALUES (?, ?, ?)
			ON CONFLICT(book_id, author_id) DO UPDATE SET position = excluded.position`,
			id, authorID, index); err != nil {
			return fmt.Errorf("link author %q: %w", author.Name, err)
		}
	}

	for index, genre := range book.Genres {
		genre = strings.TrimSpace(genre)
		if genre == "" {
			continue
		}
		genreID, err := upsertGenre(ctx, tx, genre)
		if err != nil {
			return fmt.Errorf("save genre %q: %w", genre, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_genres(book_id, genre_id, position) VALUES (?, ?, ?)
			ON CONFLICT(book_id, genre_id) DO UPDATE SET position = excluded.position`,
			id, genreID, index); err != nil {
			return fmt.Errorf("link genre %q: %w", genre, err)
		}
	}

	for index, keyword := range book.Keywords {
		keyword.Name = strings.TrimSpace(keyword.Name)
		if keyword.Name == "" {
			continue
		}
		keywordID, err := upsertKeyword(ctx, tx, keyword)
		if err != nil {
			return fmt.Errorf("save keyword %q: %w", keyword.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_keywords(book_id, keyword_id, count, position) VALUES (?, ?, ?, ?)
			ON CONFLICT(book_id, keyword_id) DO UPDATE SET
				count = excluded.count,
				position = excluded.position`,
			id, keywordID, keyword.Count, index); err != nil {
			return fmt.Errorf("link keyword %q: %w", keyword.Name, err)
		}
	}

	for index, credit := range book.Credits {
		credit.Name = strings.TrimSpace(credit.Name)
		if credit.Name == "" {
			continue
		}
		readerID, err := upsertReader(ctx, tx, credit.Name, credit.URL)
		if err != nil {
			return fmt.Errorf("save reader %q: %w", credit.Name, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_credits(book_id, role, reader_id, position) VALUES (?, ?, ?, ?)`,
			id, credit.Role, readerID, index); err != nil {
			return fmt.Errorf("link credit %q: %w", credit.Name, err)
		}
	}

	for index, link := range book.Links {
		link.URL = strings.TrimSpace(link.URL)
		if link.URL == "" {
			continue
		}
		kind := link.Kind
		if kind == "" {
			kind = librivox.LinkOther
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO book_links(book_id, kind, label, url, position) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(book_id, kind, url) DO NOTHING`,
			id, kind, link.Label, link.URL, index); err != nil {
			return fmt.Errorf("save link %s for %s: %w", link.URL, book.URL, err)
		}
	}

	for index, chapter := range book.Chapters {
		section := chapter.Section
		if section <= 0 {
			section = index + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chapters(
				book_id, section, section_label, title, mp3_url, mp3_64kb_url,
				duration, duration_seconds, reader_name, reader_url
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, section, chapter.SectionLabel, chapter.Title, chapter.MP3URL,
			chapter.MP3_64KBURL, chapter.Duration, chapter.DurationSeconds,
			chapter.ReaderName, chapter.ReaderURL); err != nil {
			return fmt.Errorf("save chapter %d for %s: %w", section, book.URL, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit book %s: %w", book.URL, err)
	}
	return nil
}

// Counts returns row counts for the database.
func (s *Store) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM search_pages),
			(SELECT COUNT(*) FROM books),
			(SELECT COUNT(*) FROM books WHERE detail_scraped_at IS NOT NULL),
			(SELECT COUNT(*) FROM authors),
			(SELECT COUNT(*) FROM genres),
			(SELECT COUNT(*) FROM keywords),
			(SELECT COUNT(*) FROM readers),
			(SELECT COUNT(*) FROM book_credits),
			(SELECT COUNT(*) FROM chapters),
			(SELECT COUNT(*) FROM book_links)`).
		Scan(&c.Pages, &c.Books, &c.DetailedBooks, &c.Authors, &c.Genres,
			&c.Keywords, &c.Readers, &c.Credits, &c.Chapters, &c.Links)
	if err != nil {
		return Counts{}, fmt.Errorf("count rows: %w", err)
	}
	return c, nil
}

func upsertAuthor(ctx context.Context, tx *sql.Tx, author librivox.Author) (int64, error) {
	name := strings.TrimSpace(author.Name)
	authorURL := strings.TrimSpace(author.URL)
	dates := strings.TrimSpace(author.Dates)
	if authorURL != "" {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM authors WHERE url = ?`, authorURL).Scan(&id)
		if err == nil {
			if _, err := tx.ExecContext(ctx, `
				UPDATE authors SET name = ?, dates = CASE WHEN ? <> '' THEN ? ELSE dates END
				WHERE id = ?`, name, dates, dates, id); err != nil {
				return 0, err
			}
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO authors(name, url, dates) VALUES (?, ?, ?)`, name, authorURL, dates)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}

	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM authors WHERE name = ? AND url IS NULL`, name).Scan(&id)
	if err == nil {
		if dates != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE authors SET dates = ? WHERE id = ?`, dates, id); err != nil {
				return 0, err
			}
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO authors(name, url, dates) VALUES (?, NULL, ?)`, name, dates)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func upsertReader(ctx context.Context, tx *sql.Tx, name, readerURL string) (int64, error) {
	name = strings.TrimSpace(name)
	readerURL = strings.TrimSpace(readerURL)
	if readerURL != "" {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM readers WHERE url = ?`, readerURL).Scan(&id)
		if err == nil {
			if _, err := tx.ExecContext(ctx, `UPDATE readers SET name = ? WHERE id = ?`, name, id); err != nil {
				return 0, err
			}
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO readers(name, url) VALUES (?, ?)`, name, readerURL)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}

	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM readers WHERE name = ? AND url IS NULL`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO readers(name, url) VALUES (?, NULL)`, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func upsertGenre(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	if _, err := tx.ExecContext(ctx, `INSERT INTO genres(name) VALUES (?) ON CONFLICT(name) DO NOTHING`, name); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM genres WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func upsertKeyword(ctx context.Context, tx *sql.Tx, keyword librivox.Keyword) (int64, error) {
	keywordURL := strings.TrimSpace(keyword.URL)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO keywords(name, url) VALUES (?, ?)
		ON CONFLICT(name) DO UPDATE SET
			url = CASE WHEN excluded.url <> '' THEN excluded.url ELSE keywords.url END`,
		keyword.Name, keywordURL); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM keywords WHERE name = ?`, keyword.Name).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339)
}
