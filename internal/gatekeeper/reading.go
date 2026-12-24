package gatekeeper

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// Reading: pages of a fixed list of sites, as plain text (ADR 0031, the second
// standing permission). The gatekeeper fetches them, and never the machine.
// Nothing goes out with a request but the address of the page.

const (
	// PagesPerDay is how many pages the creature can open in one day of ours.
	PagesPerDay = 40

	mostPage  = 4 << 20 // bytes of one page
	mostText  = 30_000  // letters that are kept of it
	firstText = 3500    // and that are shown at once
	mostLinks = 24
	shelf     = "library/"
)

// Sites are the ones it may read, as Jérôme decided on 24 December 2026.
const Sites = "Wikipedia, Wiktionary, Wikiquote, Wikibooks and Wikisource (such as https://en.wikipedia.org/wiki/Sheep, or https://en.wikipedia.org/wiki/Special:Search/wool to search), https://commons.wikimedia.org, https://www.gutenberg.org, https://docs.python.org and https://developer.mozilla.org"

var sites = regexp.MustCompile(`^(([a-z]{2,3}|simple)\.(wikipedia|wiktionary|wikiquote|wikibooks|wikisource)\.org|commons\.wikimedia\.org|www\.gutenberg\.org|docs\.python\.org|developer\.mozilla\.org)$`)

// Library fetches pages.
type Library struct {
	http *http.Client
}

// NewLibrary is one that reads the real internet.
func NewLibrary() *Library {
	dial := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		// A name on the list that points into the house is not followed.
		at, err := netip.ParseAddrPort(address)
		if err != nil || !public(at.Addr().Unmap()) || at.Port() != 443 {
			return errors.New("that is no address of the internet")
		}
		return nil
	}}
	return newLibrary(&http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 15 * time.Second, DisableKeepAlives: true, ForceAttemptHTTP2: true, MaxResponseHeaderBytes: 64 << 10})
}

func newLibrary(t http.RoundTripper) *Library {
	return &Library{&http.Client{Transport: t, Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return errors.New("it sends one from page to page")
		}
		if _, why := allowed(r.URL.String()); why != "" {
			return errors.New(why)
		}
		r.Header.Del("Referer")
		return nil
	}}}
}

// public says whether an address is one of the internet, and not of this Mac,
// the home network or a tunnel.
func public(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a) && !netip.MustParsePrefix("64:ff9b::/96").Contains(a)
}

// allowed checks an address, or says why it is not opened.
func allowed(page string) (*url.URL, string) {
	u, err := url.Parse(strings.TrimSpace(page))
	switch {
	case err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Port() != "":
		return nil, "That is no address of a page. One begins with https://."
	case !sites.MatchString(u.Host):
		return nil, "That site is not on the list. These are: " + Sites + "."
	case u.RawQuery != "" || u.ForceQuery:
		return nil, "An address with a question mark in it is not opened."
	}
	u.Fragment, u.RawFragment = "", ""
	return u, ""
}

// found is an answer of the search that the wikis have for programs.
type found struct {
	Pages []struct {
		Key         string  `json:"key"`
		Title       string  `json:"title"`
		Description *string `json:"description"`
	} `json:"pages"`
}

// search looks for words in a wiki of the list. They go to that wiki alone.
func (l *Library) search(ctx context.Context, wiki *url.URL, words string) (page, string, error) {
	words = strings.TrimSpace(strings.ReplaceAll(words, "_", " "))
	if words == "" || len(words) > 100 {
		return page{}, "One searches for some words, a hundred letters at most.", nil
	}
	res, err := l.get(ctx, "https://"+wiki.Host+"/w/rest.php/v1/search/page?limit=12&q="+url.QueryEscape(words), "application/json")
	if err != nil {
		return page{}, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return page{}, fmt.Sprintf("The search gave no answer, only the number %d.", res.StatusCode), nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, mostPage))
	if err != nil {
		return page{}, "", err
	}
	var f found
	if err := json.Unmarshal(raw, &f); err != nil {
		return page{}, "", errors.New("the search gave no list")
	}
	if len(f.Pages) == 0 {
		return page{}, "Nothing is found for that.", nil
	}
	text := fmt.Sprintf("Found on %s for %q:\n", wiki.Host, words)
	for _, p := range f.Pages {
		text += "\n" + p.Title
		if p.Description != nil {
			text += ", " + *p.Description
		}
		text += "\n  " + (&url.URL{Scheme: "https", Host: wiki.Host, Path: "/wiki/" + p.Key}).String()
	}
	return page{Name: shelf + fileName(&url.URL{Path: "/search_" + words}), Text: tidied(text) + "\n"}, "", nil
}

// page is what one gets to read.
type page struct {
	Name string // of the file it goes into
	Text string
}

// Open fetches a page as text, or says why not.
func (l *Library) Open(ctx context.Context, address string) (page, string, error) {
	u, why := allowed(address)
	if why != "" {
		return page{}, why, nil
	}
	if words, ok := strings.CutPrefix(u.Path, "/wiki/Special:Search/"); ok {
		return l.search(ctx, u, words)
	}
	res, err := l.get(ctx, u.String(), "text/html, text/plain")
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && !ue.Timeout() && strings.Contains(ue.Err.Error(), "list") {
			return page{}, "That page sends one on to a site that is not on the list.", nil
		}
		return page{}, "", err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return page{}, "There is no such page.", nil
	case res.StatusCode != http.StatusOK:
		return page{}, fmt.Sprintf("The site gave no page, only the number %d.", res.StatusCode), nil
	}
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	body := io.LimitReader(res.Body, mostPage)
	var text string
	switch kind {
	case "text/plain":
		r, err := charset.NewReader(body, res.Header.Get("Content-Type"))
		if err != nil {
			return page{}, "", err
		}
		raw, err := io.ReadAll(r)
		if err != nil {
			return page{}, "", err
		}
		text = string(raw)
	case "text/html", "application/xhtml+xml":
		r, err := charset.NewReader(body, res.Header.Get("Content-Type"))
		if err != nil {
			return page{}, "", err
		}
		doc, err := html.Parse(r)
		if err != nil {
			return page{}, "", err
		}
		text = readable(doc, res.Request.URL)
	default:
		return page{}, "That is no text, and only text can be opened.", nil
	}
	text = tidied(text)
	if text == "" {
		return page{}, "There is no text on that page.", nil
	}
	if all := []rune(text); len(all) > mostText {
		text = string(all[:mostText]) + "\n[the rest is left out]"
	}
	return page{Name: shelf + fileName(res.Request.URL), Text: "From " + res.Request.URL.String() + "\n\n" + text + "\n"}, "", nil
}

func (l *Library) get(ctx context.Context, address, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "symbios-creature/1.0 (a hobby project that reads a few pages a day)")
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en")
	return l.http.Do(req)
}

// fileName makes a plain name for a file out of an address.
func fileName(u *url.URL) string {
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		name = u.Host
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			return r
		}
		return '_'
	}, name)
	name = strings.TrimLeft(strings.TrimSuffix(strings.TrimSuffix(name, ".txt"), ".html"), "_.-")
	if name == "" {
		name = "page"
	}
	return name[:min(len(name), 50)] + ".txt"
}

// skipped are the parts of a page that are no reading matter.
var skipped = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Nav: true, atom.Header: true, atom.Footer: true, atom.Aside: true, atom.Svg: true, atom.Math: true, atom.Form: true,
	atom.Button: true, atom.Iframe: true, atom.Object: true, atom.Video: true, atom.Audio: true, atom.Select: true, atom.Textarea: true}

var blocks = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Li: true, atom.Ul: true, atom.Ol: true, atom.Dl: true,
	atom.Dt: true, atom.Dd: true, atom.Tr: true, atom.Table: true, atom.Pre: true, atom.Blockquote: true, atom.Br: true, atom.Hr: true, atom.Figure: true, atom.Figcaption: true}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// readable is the text of a page, and at its end the pages of the list that it
// points to.
func readable(doc *html.Node, base *url.URL) string {
	root := doc
	for _, want := range []func(*html.Node) bool{
		func(n *html.Node) bool { return attr(n, "id") == "mw-content-text" },
		func(n *html.Node) bool { return n.DataAtom == atom.Main },
		func(n *html.Node) bool { return n.DataAtom == atom.Article },
		func(n *html.Node) bool { return attr(n, "role") == "main" },
		func(n *html.Node) bool { return n.DataAtom == atom.Body },
	} {
		if n := find(doc, want, 0); n != nil {
			root = n
			break
		}
	}
	var b strings.Builder
	var links []string
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if depth > 400 || b.Len() > 8*mostText {
			return
		}
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)
			return
		case html.ElementNode:
			class := " " + attr(n, "class") + " "
			if skipped[n.DataAtom] || strings.Contains(class, " mw-editsection ") || strings.Contains(class, " reference ") || strings.Contains(class, " navbox ") || strings.Contains(class, " noprint ") || attr(n, "hidden") != "" || attr(n, "aria-hidden") == "true" {
				return
			}
			if n.DataAtom == atom.A && len(links) < mostLinks {
				if to, err := base.Parse(attr(n, "href")); err == nil {
					if u, why := allowed(to.String()); why == "" && u.String() != base.String() && !strings.Contains(path.Base(u.Path), ":") && !slices.Contains(links, u.String()) && len(u.String()) < 200 {
						links = append(links, u.String())
					}
				}
			}
		}
		if blocks[n.DataAtom] {
			b.WriteString("\n")
		}
		if n.DataAtom == atom.Td || n.DataAtom == atom.Th {
			b.WriteString("  ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
		if blocks[n.DataAtom] {
			b.WriteString("\n")
		}
	}
	walk(root, 0)
	text := tidied(b.String())
	if len(links) > 0 && text != "" {
		if all := []rune(text); len(all) > mostText-6000 {
			text = string(all[:mostText-6000]) + "\n[the rest is left out]"
		}
		text += "\n\nIt points to:\n" + strings.Join(links, "\n")
	}
	return text
}

func find(n *html.Node, want func(*html.Node) bool, depth int) *html.Node {
	if n.Type == html.ElementNode && want(n) {
		return n
	}
	if depth > 400 {
		return nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if got := find(c, want, depth+1); got != nil {
			return got
		}
	}
	return nil
}

// tidied takes out empty lines, and everything that steers a screen.
func tidied(s string) string {
	var out []string
	empty := true
	for line := range strings.Lines(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")) {
		line = strings.Map(func(r rune) rune {
			if r == '\n' {
				return -1
			}
			if r == '\t' || unicode.IsSpace(r) {
				return ' '
			}
			if !unicode.IsPrint(r) {
				return -1
			}
			return r
		}, line)
		line = strings.TrimRight(line, " ")
		if strings.TrimSpace(line) == "" {
			if !empty {
				out = append(out, "")
			}
			empty = true
			continue
		}
		empty = false
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
