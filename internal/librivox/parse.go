package librivox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	pageNumberRe   = regexp.MustCompile(`data-page_number="(\d+)"`)
	keywordCountRe = regexp.MustCompile(`\((\d+)\)\s*$`)
)

type searchEnvelope struct {
	Input struct {
		SearchPage string `json:"search_page"`
	} `json:"input"`
	Results    string `json:"results"`
	Pagination string `json:"pagination"`
	Status     string `json:"status"`
}

// ParseSearchResponse parses the JSON response from /search/get_results.
// The results and pagination fields contain HTML fragments.
func ParseSearchResponse(data []byte) (ListingPage, error) {
	var env searchEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return ListingPage{}, fmt.Errorf("decode search response: %w", err)
	}
	if env.Status != "SUCCESS" {
		return ListingPage{}, fmt.Errorf("search response status %q", env.Status)
	}

	page := ListingPage{TotalPages: 1}
	if n, err := strconv.Atoi(strings.TrimSpace(env.Input.SearchPage)); err == nil && n > 0 {
		page.Page = n
		page.TotalPages = n
	}
	for _, m := range pageNumberRe.FindAllStringSubmatch(env.Pagination, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > page.TotalPages {
			page.TotalPages = n
		}
	}

	results := strings.TrimSpace(env.Results)
	if results == "" || results == "No results" {
		return page, nil
	}

	doc, err := parseHTML("<html><body>" + results + "</body></html>")
	if err != nil {
		return ListingPage{}, fmt.Errorf("parse search results HTML: %w", err)
	}
	for _, li := range findAll(doc, byClass("catalog-result")) {
		item := parseListingItem(li)
		if item.URL != "" && item.Title != "" {
			page.Items = append(page.Items, item)
		}
	}
	return page, nil
}

func parseListingItem(li *html.Node) ListingItem {
	var item ListingItem
	if h3 := findFirst(li, byTag("h3")); h3 != nil {
		if a := findFirst(h3, byTag("a")); a != nil {
			item.URL = strings.TrimSpace(attr(a, "href"))
			item.Title = nodeText(a)
		}
	}
	if item.URL != "" {
		item.Slug = SlugFromURL(item.URL)
	}
	if cover := findFirst(li, byClass("book-cover")); cover != nil {
		if img := findFirst(cover, byTag("img")); img != nil {
			item.CoverURL = strings.TrimSpace(attr(img, "src"))
		}
	}
	if author := findFirst(li, byClass("book-author")); author != nil {
		item.Authors = parseAuthors(author)
	}
	if meta := findFirst(li, byClass("book-meta")); meta != nil {
		parts := strings.Split(nodeText(meta), "|")
		if len(parts) > 0 {
			item.Completion = strings.TrimSpace(parts[0])
		}
		if len(parts) > 1 {
			item.RecordingType = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			item.Language = strings.TrimSpace(parts[2])
		}
	}
	if dl := findFirst(li, byClass("download-btn")); dl != nil {
		if a := findFirst(dl, byTag("a")); a != nil {
			item.ZipURL = strings.TrimSpace(attr(a, "href"))
		}
		if span := findFirst(dl, byTag("span")); span != nil {
			item.ZipSize = nodeText(span)
		}
	}
	return item
}

// ParseBookPage parses one LibriVox book page HTML document.
func ParseBookPage(data []byte) (Book, error) {
	doc, err := parseHTML(string(data))
	if err != nil {
		return Book{}, fmt.Errorf("parse book HTML: %w", err)
	}

	// The site header also has h1 elements (the logo and the menu label),
	// so read the title from the book page block only.
	var h1 *html.Node
	for _, page := range findAll(doc, byClass("page")) {
		if !hasClass(page, "book-page") {
			continue
		}
		if found := findFirst(page, byTag("h1")); found != nil && !hasClass(found, "logo") && !hasClass(found, "assistive-text") {
			h1 = found
			break
		}
	}
	if h1 == nil {
		return Book{}, errors.New("book title not found")
	}
	book := Book{Title: nodeText(h1)}
	if book.Title == "" {
		return Book{}, errors.New("book title not found")
	}

	if author := findFirst(doc, byClass("book-page-author")); author != nil {
		book.Authors = parseAuthors(author)
	}
	if desc := findFirst(doc, byClass("description")); desc != nil {
		book.Description = textWithBreaks(desc)
		book.DescriptionHTML = innerHTML(desc)
	}

	for _, p := range findAll(doc, byClass("book-page-genre")) {
		span := findFirst(p, byTag("span"))
		label := strings.TrimSpace(strings.TrimSuffix(nodeText(span), ":"))
		switch label {
		case "Genre(s)":
			rest := nodeText(p)
			if span != nil {
				rest = strings.TrimSpace(strings.TrimPrefix(rest, nodeText(span)))
			}
			for _, g := range strings.Split(rest, ",") {
				if g = clean(g); g != "" {
					book.Genres = append(book.Genres, g)
				}
			}
		case "Language":
			rest := nodeText(p)
			if span != nil {
				rest = strings.TrimSpace(strings.TrimPrefix(rest, nodeText(span)))
			}
			book.Language = clean(rest)
		case "Keyword(s)":
			book.Keywords = append(book.Keywords, parseKeywords(p)...)
		}
	}

	parseCover(doc, &book)
	parseListenDownload(doc, &book)
	parseProductionDetails(doc, &book)
	parseSidebarLinks(doc, &book)
	parseChapters(doc, &book)
	return book, nil
}

func parseCover(doc *html.Node, book *Book) {
	cover := findFirst(doc, byClass("book-page-book-cover"))
	if cover == nil {
		return
	}
	if img := findFirst(cover, byTag("img")); img != nil {
		book.CoverURL = strings.TrimSpace(attr(img, "src"))
	}
	for _, a := range findAll(cover, byClass("download-cover")) {
		href := strings.TrimSpace(attr(a, "href"))
		label := strings.ToLower(nodeText(a))
		switch {
		case strings.Contains(label, "cover art"):
			book.CoverArtURL = href
		case strings.Contains(label, "cd case") || strings.Contains(label, "insert"):
			book.CoverPDFURL = href
		}
	}
}

type dlPair struct {
	label string
	value *html.Node
}

func parseDL(dl *html.Node) []dlPair {
	var pairs []dlPair
	var label string
	for c := dl.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "dt":
			label = strings.TrimSpace(strings.TrimSuffix(nodeText(c), ":"))
		case "dd":
			pairs = append(pairs, dlPair{label: label, value: c})
		}
	}
	return pairs
}

func parseListenDownload(doc *html.Node, book *Book) {
	for _, dl := range findAll(doc, byClass("listen-download")) {
		for _, pair := range parseDL(dl) {
			a := findFirst(pair.value, byTag("a"))
			if a == nil {
				continue
			}
			href := strings.TrimSpace(attr(a, "href"))
			if href == "" {
				continue
			}
			label := pair.label
			lower := strings.ToLower(label)
			kind := LinkOther
			switch {
			case strings.Contains(lower, "zip"):
				kind = LinkZip
			case strings.Contains(lower, "itunes"):
				kind = LinkItunes
			case strings.Contains(lower, "rss"):
				kind = LinkRSS
			case strings.Contains(lower, "torrent"):
				kind = LinkTorrent
			}
			book.Links = append(book.Links, Link{Kind: kind, Label: label, URL: href})
		}
	}
}

var creditRoles = map[string]string{
	"Read by":          RoleReader,
	"Book Coordinator": RoleBookCoordinator,
	"Meta Coordinator": RoleMetaCoordinator,
	"Proof Listener":   RoleProofListener,
}

func parseProductionDetails(doc *html.Node, book *Book) {
	for _, dl := range findAll(doc, byClass("product-details")) {
		for _, pair := range parseDL(dl) {
			switch pair.label {
			case "Running Time":
				book.RunningTime = nodeText(pair.value)
				book.RunningTimeSeconds = clockSeconds(book.RunningTime)
			case "Zip file size":
				book.ZipSize = nodeText(pair.value)
			case "Catalog date":
				book.CatalogDate = nodeText(pair.value)
			case "Read by", "Book Coordinator", "Meta Coordinator", "Proof Listener":
				role := creditRoles[pair.label]
				links := findAll(pair.value, byTag("a"))
				if len(links) == 0 {
					if name := nodeText(pair.value); name != "" {
						book.Credits = append(book.Credits, Credit{Role: role, Name: name})
					}
					continue
				}
				for _, a := range links {
					name := nodeText(a)
					if name == "" {
						continue
					}
					book.Credits = append(book.Credits, Credit{
						Role: role,
						Name: name,
						URL:  strings.TrimSpace(attr(a, "href")),
					})
				}
			}
		}
	}
}

func parseSidebarLinks(doc *html.Node, book *Book) {
	for _, h4 := range findAll(doc, byTag("h4")) {
		if !strings.EqualFold(nodeText(h4), "Links") || h4.Parent == nil {
			continue
		}
		for _, a := range findAll(h4.Parent, byTag("a")) {
			href := strings.TrimSpace(attr(a, "href"))
			if href == "" {
				continue
			}
			label := nodeText(a)
			lower := strings.ToLower(label)
			kind := LinkOther
			switch {
			case strings.Contains(lower, "internet archive"):
				kind = LinkArchive
			case strings.Contains(lower, "online text"):
				kind = LinkOnlineText
			case strings.Contains(lower, "wikipedia"):
				kind = LinkWikipedia
			case strings.Contains(lower, "m4b"):
				kind = LinkM4B
			}
			book.Links = append(book.Links, Link{Kind: kind, Label: label, URL: href})
		}
	}
}

func parseChapters(doc *html.Node, book *Book) {
	table := findFirst(doc, byClass("chapter-download"))
	if table == nil {
		return
	}
	tbody := findFirst(table, byTag("tbody"))
	if tbody == nil {
		return
	}
	index := 0
	for _, tr := range findAll(tbody, byTag("tr")) {
		tds := directChildren(tr, "td")
		if len(tds) < 4 {
			continue
		}
		index++
		ch := Chapter{Section: index}
		if a := findFirst(tds[0], byClass("play-btn")); a != nil {
			ch.MP3_64KBURL = strings.TrimSpace(attr(a, "href"))
		}
		label := nodeText(tds[0])
		label = strings.TrimSpace(strings.TrimPrefix(label, "Play"))
		ch.SectionLabel = label
		if n, err := strconv.Atoi(label); err == nil && n > 0 {
			ch.Section = n
		}
		if a := findFirst(tds[1], byClass("chapter-name")); a != nil {
			ch.MP3URL = strings.TrimSpace(attr(a, "href"))
			ch.Title = nodeText(a)
		} else {
			ch.Title = nodeText(tds[1])
		}
		if a := findFirst(tds[2], byTag("a")); a != nil {
			ch.ReaderName = nodeText(a)
			ch.ReaderURL = strings.TrimSpace(attr(a, "href"))
		} else {
			ch.ReaderName = nodeText(tds[2])
		}
		ch.Duration = nodeText(tds[3])
		ch.DurationSeconds = clockSeconds(ch.Duration)
		book.Chapters = append(book.Chapters, ch)
	}
}

func parseAuthors(container *html.Node) []Author {
	var authors []Author
	for _, a := range findAll(container, byTag("a")) {
		name := textExcept(a, "dod-dob")
		if name == "" {
			continue
		}
		dates := ""
		if span := findFirst(a, byClass("dod-dob")); span != nil {
			raw := nodeText(span)
			raw = strings.TrimPrefix(raw, "(")
			raw = strings.TrimSuffix(raw, ")")
			dates = clean(raw)
		}
		authors = append(authors, Author{
			Name:  name,
			URL:   strings.TrimSpace(attr(a, "href")),
			Dates: dates,
		})
	}
	if len(authors) == 0 {
		if name := nodeText(container); name != "" {
			authors = append(authors, Author{Name: name})
		}
	}
	return authors
}

func parseKeywords(p *html.Node) []Keyword {
	var items []Keyword
	var cur *Keyword
	flush := func() {
		if cur != nil {
			cur.Name = clean(cur.Name)
			if cur.Name != "" {
				items = append(items, *cur)
			}
		}
		cur = nil
	}
	addText := func(raw string) {
		parts := strings.Split(raw, ",")
		for i, part := range parts {
			if i > 0 {
				flush()
			}
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if cur == nil {
				cur = &Keyword{}
			}
			if m := keywordCountRe.FindStringSubmatch(part); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil {
					cur.Count = n
				}
				if cur.Name == "" {
					cur.Name = strings.TrimSpace(keywordCountRe.ReplaceAllString(part, ""))
				}
			} else if cur.Name == "" {
				cur.Name = part
			} else if cur.URL != "" {
				cur.Name += " " + part
			}
		}
	}
	for c := p.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.ElementNode:
			switch c.Data {
			case "a":
				flush()
				cur = &Keyword{
					Name: clean(textContent(c)),
					URL:  strings.TrimSpace(attr(c, "href")),
				}
			case "span":
				// The "Keyword(s):" label.
			}
		case html.TextNode:
			addText(c.Data)
		}
	}
	flush()
	return items
}

// SlugFromURL returns the last path segment of a LibriVox book URL.
func SlugFromURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return strings.Trim(strings.TrimSpace(rawURL), "/")
	}
	slug := strings.Trim(u.Path, "/")
	if decoded, err := url.PathUnescape(slug); err == nil {
		slug = decoded
	}
	return slug
}

func parseHTML(data string) (*html.Node, error) {
	return html.Parse(strings.NewReader(data))
}

func hasClass(n *html.Node, class string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func byClass(class string) func(*html.Node) bool {
	return func(n *html.Node) bool { return hasClass(n, class) }
}

func byTag(tag string) func(*html.Node) bool {
	return func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == tag }
}

func findFirst(n *html.Node, match func(*html.Node) bool) *html.Node {
	if n == nil {
		return nil
	}
	if match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findFirst(c, match); found != nil {
			return found
		}
	}
	return nil
}

func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	if n == nil {
		return out
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if match(node) {
			out = append(out, node)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

func directChildren(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			out = append(out, c)
		}
	}
	return out
}

func attr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	if n == nil {
		return ""
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(textContent(c))
	}
	return b.String()
}

func nodeText(n *html.Node) string {
	return clean(textContent(n))
}

func textExcept(n *html.Node, skipClass string) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && hasClass(node, skipClass) {
			return
		}
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return clean(b.String())
}

func textWithBreaks(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		switch node.Type {
		case html.TextNode:
			b.WriteString(node.Data)
		case html.ElementNode:
			if node.Data == "br" {
				b.WriteString("\n")
				return
			}
			for c := node.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
	}
	walk(n)

	rawLines := strings.Split(b.String(), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		lines = append(lines, clean(line))
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func innerHTML(n *html.Node) string {
	var b bytes.Buffer
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&b, c)
	}
	return strings.TrimSpace(b.String())
}

func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func clockSeconds(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	sec, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || h < 0 || m < 0 || sec < 0 {
		return 0
	}
	return h*3600 + m*60 + sec
}
