package lyrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const redBaseURL = "https://lrc.red"

// durationTolerance is how far a hit's duration may be from the track's
// for the hit to count as the same recording.
const durationTolerance = 3 * time.Second

// LRCRed searches lrc.red by artist and title, takes the first hit of the
// same artist and duration, and fetches its LRC file by ISRC.
type LRCRed struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
}

type lrcredHit struct {
	ISRC     string   `json:"isrc"`
	Artist   string   `json:"artist"`
	Duration *float64 `json:"duration"`
}

func (l *LRCRed) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	// the search misses words with an apostrophe inside, like "don't"
	query := strings.NewReplacer("'", "", "\u2018", "", "\u2019", "", "`", "").Replace(strings.TrimSpace(artist + " " + song))

	var resp struct {
		Hits []lrcredHit `json:"hits"`
	}
	u := l.BaseURL + "/search.json?" + url.Values{"q": {query}}.Encode()
	if err := getJSON(ctx, l.HTTPClient, l.Limiter, u, &resp); err != nil {
		return "", err
	}

	for _, hit := range resp.Hits {
		if !sameDuration(hit.Duration, duration) || !sameArtist(hit.Artist, artist) {
			continue
		}
		return l.file(ctx, hit.ISRC)
	}
	return "", ErrTrackNotFound
}

func (l *LRCRed) String() string {
	return "lrcred"
}

func (l *LRCRed) file(ctx context.Context, isrc string) (string, error) {
	if err := l.Limiter.Wait(ctx); err != nil {
		return "", err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.BaseURL+"/s/"+url.PathEscape(isrc)+".lrc", nil)
	resp, err := l.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("req file: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrTrackNotFound
	}
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	if strings.TrimSpace(string(body)) == "" {
		return "", ErrTrackNotFound
	}
	return string(body), nil
}

// sameDuration tells whether a hit lasts as long as the track, give or
// take durationTolerance; without a track duration any hit does.
func sameDuration(hit *float64, track time.Duration) bool {
	if track <= 0 {
		return true
	}
	if hit == nil {
		return false
	}
	diff := time.Duration(*hit*float64(time.Second)) - track
	return diff.Abs() <= durationTolerance
}

// sameArtist tells whether one artist name holds the other, case aside:
// "The Band" and "The Band feat. X".
func sameArtist(hit, track string) bool {
	hit, track = strings.ToLower(strings.TrimSpace(hit)), strings.ToLower(strings.TrimSpace(track))
	if track == "" {
		return true
	}
	return hit != "" && (strings.Contains(hit, track) || strings.Contains(track, hit))
}

// getJSON waits for the limiter, gets u and decodes it into v; 404 is
// ErrTrackNotFound.
func getJSON(ctx context.Context, client *http.Client, limiter *rate.Limiter, u string, v any) error {
	if err := limiter.Wait(ctx); err != nil {
		return err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("req: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrTrackNotFound
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
