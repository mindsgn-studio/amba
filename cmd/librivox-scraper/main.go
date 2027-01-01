// Command librivox-scraper scrapes the LibriVox catalog into SQLite.
// It saves book data and link URLs only; it never downloads audio files.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mindsgn-studio/amba/internal/librivox"
	"github.com/mindsgn-studio/amba/internal/librivox/store"
)

func main() {
	dbPath := flag.String("db", "librivox.db", "path to the SQLite database")
	from := flag.Int("from", 1, "first title page to scrape")
	to := flag.Int("to", 0, "last title page to scrape (0 reads the last page from the site)")
	delay := flag.Duration("delay", 500*time.Millisecond, "minimum time between HTTP requests")
	refresh := flag.Bool("refresh", false, "re-fetch pages and books that were saved before")
	limit := flag.Int("limit", 0, "maximum book pages to fetch in this run (0 means no limit)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()

	scraper := &librivox.Scraper{
		Client:  librivox.NewClient(librivox.ClientOptions{Delay: *delay}),
		Store:   st,
		Refresh: *refresh,
		Limit:   *limit,
		Logf:    func(format string, args ...any) { log.Printf(format, args...) },
	}

	stats, err := scraper.Run(ctx, librivox.RunOptions{From: *from, To: *to})
	if err != nil {
		log.Fatalf("scrape: %v", err)
	}
	counts, err := st.Counts(context.Background())
	if err != nil {
		log.Fatalf("count rows: %v", err)
	}
	fmt.Printf("Run done: pages fetched %d, pages skipped %d, books listed %d, details fetched %d, failed pages %d, failed books %d\n",
		stats.PagesFetched, stats.PagesSkipped, stats.BooksListed,
		stats.DetailsFetched, stats.FailedPages, stats.FailedBooks)
	fmt.Printf("Database %s: pages %d, books %d, detailed books %d, authors %d, genres %d, keywords %d, readers %d, credits %d, chapters %d, links %d\n",
		*dbPath, counts.Pages, counts.Books, counts.DetailedBooks,
		counts.Authors, counts.Genres, counts.Keywords, counts.Readers,
		counts.Credits, counts.Chapters, counts.Links)
}
