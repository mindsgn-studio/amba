package librivox

import (
	"context"
	"errors"
	"fmt"
)

// Store is the persistence layer used by the scraper.
type Store interface {
	// RecordPage marks a listing page as fetched.
	RecordPage(ctx context.Context, page, count int) error
	// PageRecorded reports whether a listing page was fetched before.
	PageRecorded(ctx context.Context, page int) (bool, error)
	// UpsertListing saves one book card from a listing page.
	UpsertListing(ctx context.Context, page, position int, item ListingItem) error
	// PendingBookURLs returns the book URLs on a listing page. When
	// includeDetailed is false, books with saved detail pages are left out.
	PendingBookURLs(ctx context.Context, page int, includeDetailed bool) ([]string, error)
	// SaveBookDetail saves a parsed book page and marks its detail as fetched.
	SaveBookDetail(ctx context.Context, book Book) error
}

// Scraper walks LibriVox listing pages, saves each book card, then fetches
// and saves each book page. It can resume from the database.
type Scraper struct {
	Client  *Client
	Store   Store
	Refresh bool
	Limit   int
	Logf    func(format string, args ...any)
}

// RunOptions selects the listing page range. A To value of zero makes the
// scraper read the last page number from the first listing page.
type RunOptions struct {
	From int
	To   int
}

// Stats counts the work done by one Run call.
type Stats struct {
	PagesFetched   int
	PagesSkipped   int
	BooksListed    int
	DetailsFetched int
	FailedPages    int
	FailedBooks    int
}

// Run scrapes listing pages and book detail pages in order. Listing and book
// failures are logged and counted; the run continues with the next item.
// Database errors and cancellation stop the run.
func (s *Scraper) Run(ctx context.Context, opts RunOptions) (Stats, error) {
	var stats Stats
	if s.Client == nil || s.Store == nil {
		return stats, errors.New("scraper: client and store are required")
	}
	from := opts.From
	if from <= 0 {
		from = 1
	}

	lastPage := opts.To
	var firstPage *ListingPage
	if lastPage <= 0 {
		s.logf("fetching listing page %d to find the last page", from)
		page, err := s.Client.ListingPage(ctx, from)
		if err != nil {
			return stats, fmt.Errorf("find last listing page: %w", err)
		}
		firstPage = &page
		lastPage = page.TotalPages
		if lastPage < from {
			lastPage = from
		}
	}
	s.logf("scraping title pages %d to %d", from, lastPage)

	for page := from; page <= lastPage; page++ {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if s.Limit > 0 && stats.DetailsFetched >= s.Limit {
			break
		}
		limitReached, err := s.processPage(ctx, page, firstPage, &stats)
		if err != nil {
			return stats, err
		}
		firstPage = nil
		s.logf("page %d/%d done: pages fetched %d, pages skipped %d, books listed %d, details fetched %d, failed pages %d, failed books %d",
			page, lastPage, stats.PagesFetched, stats.PagesSkipped, stats.BooksListed, stats.DetailsFetched, stats.FailedPages, stats.FailedBooks)
		if limitReached {
			break
		}
	}
	return stats, nil
}

func (s *Scraper) processPage(ctx context.Context, page int, prefetched *ListingPage, stats *Stats) (bool, error) {
	recorded, err := s.Store.PageRecorded(ctx, page)
	if err != nil {
		return false, fmt.Errorf("check listing page %d: %w", page, err)
	}
	if !s.Refresh && recorded {
		stats.PagesSkipped++
	} else {
		var listing ListingPage
		if prefetched != nil {
			listing = *prefetched
		} else {
			fetched, err := s.Client.ListingPage(ctx, page)
			if err != nil {
				stats.FailedPages++
				s.logf("listing page %d failed: %v", page, err)
				return false, nil
			}
			listing = fetched
		}
		for index, item := range listing.Items {
			if err := s.Store.UpsertListing(ctx, page, index, item); err != nil {
				return false, fmt.Errorf("save listing page %d item %d: %w", page, index, err)
			}
			stats.BooksListed++
		}
		if err := s.Store.RecordPage(ctx, page, len(listing.Items)); err != nil {
			return false, fmt.Errorf("record listing page %d: %w", page, err)
		}
		stats.PagesFetched++
	}

	urls, err := s.Store.PendingBookURLs(ctx, page, s.Refresh)
	if err != nil {
		return false, fmt.Errorf("pending books for page %d: %w", page, err)
	}
	for _, bookURL := range urls {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if s.Limit > 0 && stats.DetailsFetched >= s.Limit {
			return true, nil
		}
		book, err := s.Client.BookPage(ctx, bookURL)
		if err != nil {
			stats.FailedBooks++
			s.logf("book %s failed: %v", bookURL, err)
			continue
		}
		if err := s.Store.SaveBookDetail(ctx, book); err != nil {
			return false, fmt.Errorf("save book %s: %w", bookURL, err)
		}
		stats.DetailsFetched++
	}
	return false, nil
}

func (s *Scraper) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}
