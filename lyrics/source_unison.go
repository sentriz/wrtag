package lyrics

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/time/rate"
)

const unisonBaseURL = "https://unison.boidu.dev"

// Unison asks the Unison lyrics API (unison.betterlyrics.org). TTML, which
// players do not read from a tag, counts as not found.
type Unison struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
}

type unisonResponse struct {
	Data *struct {
		Format string `json:"format"` // lrc, plain, ttml
		Lyrics string `json:"lyrics"`
	} `json:"data"`
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (u *Unison) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	q := url.Values{"artist": {artist}, "song": {song}}
	if duration > 0 {
		q.Set("duration", fmt.Sprintf("%.0f", duration.Seconds()))
	}

	var resp unisonResponse
	if err := getJSON(ctx, u.HTTPClient, u.Limiter, u.BaseURL+"/lyrics?"+q.Encode(), &resp); err != nil {
		return "", err
	}
	if resp.Data == nil {
		return "", fmt.Errorf("unison: %s (%s)", resp.Error, resp.Code)
	}
	if resp.Data.Format == "ttml" || resp.Data.Lyrics == "" {
		return "", ErrTrackNotFound
	}
	return resp.Data.Lyrics, nil
}

func (u *Unison) String() string {
	return "unison"
}
