// Package lyrics provides functionality for fetching song lyrics from various sources.
// It supports multiple lyrics providers including LRCLib, lrc.red, lrcmux, Unison, Genius, and Musixmatch.
package lyrics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.senan.xyz/wrtag/clientutil"
	"golang.org/x/net/html"
	"golang.org/x/time/rate"
)

type Source interface {
	Search(ctx context.Context, artist, song string, duration time.Duration) (string, error)
}

const browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"

func NewSource(name string) (Source, error) {
	browserClient := clientutil.Wrap(nil,
		clientutil.WithUserAgent(browserUA),
	)
	switch name {
	case "genius":
		return &Genius{browserClient, rate.NewLimiter(rate.Every(500*time.Millisecond), 1)}, nil
	case "musixmatch":
		return &Musixmatch{browserClient, rate.NewLimiter(rate.Every(500*time.Millisecond), 1)}, nil
	case "lrclib":
		return &LRCLib{&http.Client{}, rate.NewLimiter(rate.Every(time.Minute/180), 1)}, nil
	case "lrcred":
		return &LRCRed{redBaseURL, &http.Client{}, rate.NewLimiter(rate.Every(500*time.Millisecond), 1)}, nil
	case "lrcmux":
		return &Lrcmux{lrcmuxBaseURL, &http.Client{}, rate.NewLimiter(rate.Every(500*time.Millisecond), 1)}, nil
	case "unison":
		return &Unison{unisonBaseURL, &http.Client{}, rate.NewLimiter(rate.Every(500*time.Millisecond), 1)}, nil
	default:
		return nil, errors.New("unknown source")
	}
}

var ErrTrackNotFound = errors.New("track not found")

type MultiSource []Source

func (ms MultiSource) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	for _, src := range ms {
		lyricData, err := src.Search(ctx, artist, song, duration)
		if err != nil && !errors.Is(err, ErrTrackNotFound) {
			return "", err
		}
		if lyricData != "" {
			return lyricData, nil
		}
		// if we got empty lyrics without ErrTrackNotFound, the track was found but has no lyrics
		// stop trying other sources
		if err == nil {
			return "", nil
		}
	}
	return "", ErrTrackNotFound
}

func (ms MultiSource) String() string {
	var parts []string
	for _, s := range ms {
		parts = append(parts, fmt.Sprint(s))
	}
	return strings.Join(parts, ", ")
}

func findDocumentText(n *html.Node, buf *strings.Builder) {
	if n == nil {
		return
	}

	for n := range n.Descendants() {
		switch n.Type {
		case html.TextNode:
			buf.WriteString(n.Data)
		case html.ElementNode:
			switch n.Data {
			case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "br":
				buf.WriteString("\n")
			}
		}
	}
}
