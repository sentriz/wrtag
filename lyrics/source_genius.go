package lyrics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/time/rate"
)

var geniusBaseURL = `https://genius.com`
var geniusSelectContent = cascadia.MustCompile(`div[class^="Lyrics__Container-"]`)
var geniusSelectExclude = cascadia.MustCompile(`[data-exclude-from-selection="true"]`)
var geniusEsc = strings.NewReplacer(
	" ", "-",
	"&", "and",
	"'", "",
	"(", "",
	")", "",
	"[", "",
	"]", "",
	".", "",
	"/", "",
	"?", "",
	"%", "", // else JoinPath takes it for an escape and drops the page
	"!", "",
	",", "",
)

type Genius struct {
	HTTPClient *http.Client
	Limiter    *rate.Limiter
}

func (g *Genius) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	text, err := "", ErrTrackNotFound
	for _, page := range geniusPages(artist, song) {
		if text, err = g.fetch(ctx, page); !errors.Is(err, ErrTrackNotFound) {
			break
		}
	}
	return text, err
}

// geniusPages are the names a song's page may have: Genius writes them without
// accents ("Die-arzte-..."), so that is asked first.
func geniusPages(artist, song string) []string {
	// use genius case rules to miminise redirects
	page := []rune(strings.ToLower(fmt.Sprintf("%s-%s-lyrics", artist, song)))
	page[0] = unicode.ToUpper(page[0])

	exact := geniusEsc.Replace(string(page))
	plain := geniusEsc.Replace(withoutAccents(string(page)))
	if plain == exact {
		return []string{exact}
	}
	return []string{plain, exact}
}

// withoutAccents drops the accents of latin letters; in other scripts a mark may
// make another letter ("й").
func withoutAccents(name string) string {
	var out strings.Builder
	latin := false
	for _, r := range norm.NFD.String(name) {
		if !unicode.Is(unicode.Mn, r) {
			latin = unicode.Is(unicode.Latin, r)
		} else if latin {
			continue
		}
		out.WriteRune(r)
	}
	return norm.NFC.String(out.String())
}

func (g *Genius) fetch(ctx context.Context, page string) (string, error) {
	if err := g.Limiter.Wait(ctx); err != nil {
		return "", err
	}

	url, _ := url.Parse(geniusBaseURL)
	url = url.JoinPath(page)

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url.String(), nil)
	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("req page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrTrackNotFound
	}
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("genius returned non 2xx: %d", resp.StatusCode)
	}

	node, err := html.Parse(resp.Body)
	if err != nil {
		return "", fmt.Errorf("parse page: %w", err)
	}

	var out strings.Builder
	for _, container := range cascadia.QueryAll(node, geniusSelectContent) {
		for _, excluded := range cascadia.QueryAll(container, geniusSelectExclude) {
			excluded.Parent.RemoveChild(excluded)
		}
		findDocumentText(container, &out)
		out.WriteString("\n")
	}

	return strings.TrimSpace(out.String()), nil
}

func (g *Genius) String() string {
	return "genius"
}
