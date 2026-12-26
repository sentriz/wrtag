package lyrics

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const lrcmuxBaseURL = "https://api.lrcmux.dev"

// lrcmuxSources are the services lrcmux asks for us; a response from any
// other is refused.
const lrcmuxSources = "deezer,genius,kugou,lrclib,netease,ytmusic"

// Lrcmux asks lrcmux, which gathers lyrics from several services, and
// returns LRC when the lines have times, else plain text.
type Lrcmux struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
}

type lrcmuxResponse struct {
	Meta struct {
		Level        string `json:"level"` // word, line, none
		Instrumental bool   `json:"instrumental"`
		Source       struct {
			ID string `json:"id"`
		} `json:"source"`
	} `json:"meta"`
	Lines []struct {
		Text  string `json:"text"`
		Start *int64 `json:"start"` // milliseconds
	} `json:"lines"`
}

func (l *Lrcmux) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	q := url.Values{"artist": {artist}, "title": {song}, "sources": {lrcmuxSources}}
	if duration > 0 {
		q.Set("duration", fmt.Sprintf("%.0f", duration.Seconds()))
	}

	var resp lrcmuxResponse
	if err := getJSON(ctx, l.HTTPClient, l.Limiter, l.BaseURL+"/get?"+q.Encode(), &resp); err != nil {
		return "", err
	}
	if !slices.Contains(strings.Split(lrcmuxSources, ","), resp.Meta.Source.ID) {
		return "", fmt.Errorf("response from a source not asked for: %q", resp.Meta.Source.ID)
	}
	if resp.Meta.Instrumental {
		return "", nil
	}

	var lrc, plain strings.Builder
	for _, line := range resp.Lines {
		plain.WriteString(line.Text + "\n")
		if line.Start != nil && resp.Meta.Level != "none" {
			fmt.Fprintf(&lrc, "[%s] %s\n", lrcTime(*line.Start), line.Text)
		}
	}
	if lrc.Len() > 0 {
		return strings.TrimSuffix(lrc.String(), "\n"), nil
	}
	if strings.TrimSpace(plain.String()) == "" {
		return "", ErrTrackNotFound
	}
	return strings.TrimSuffix(plain.String(), "\n"), nil
}

func (l *Lrcmux) String() string {
	return "lrcmux"
}

// lrcTime writes milliseconds as an LRC time, mm:ss.cc: 83456 is 01:23.46.
func lrcTime(ms int64) string {
	cs := (max(ms, 0) + 5) / 10
	return fmt.Sprintf("%02d:%02d.%02d", cs/6000, cs/100%60, cs%100)
}
