// Package acoustid provides an HTTP client for the AcoustID web service.
package acoustid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.senan.xyz/wrtag/clientutil"
	"golang.org/x/time/rate"
)

const (
	DefaultBaseURL = "https://api.acoustid.org/v2/"
	DefaultTimeout = 30 * time.Second
)

var (
	ErrMissingAPIKey     = errors.New("acoustid application API key is not configured")
	ErrMissingUserKey    = errors.New("acoustid user API key is not configured")
	ErrInvalidSubmission = errors.New("invalid acoustid submission")
)

// Client makes AcoustID API requests.
type Client struct {
	BaseURL string
	APIKey  string
	// UserAPIKey is sent as the Acoustid-User-Key header when set. AcoustID
	// will require it for lookups starting 2027-01-01, and requires it for
	// submissions.
	UserAPIKey    string
	ClientVersion string
	HTTPClient    *http.Client
	Limiter       *rate.Limiter
}

// LookupResponse is a response from the /lookup endpoint.
type LookupResponse struct {
	Status  string         `json:"status"`
	Error   *Error         `json:"error,omitempty"`
	Results []LookupResult `json:"results"`
}

// Error is an error returned by the AcoustID web service.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// LookupResult is one result from an AcoustID fingerprint lookup.
type LookupResult struct {
	ID         string      `json:"id"`
	Score      float64     `json:"score"`
	Recordings []Recording `json:"recordings"`
}

// Recording is a MusicBrainz recording linked to an AcoustID result.
type Recording struct {
	ID       string    `json:"id"`
	Releases []Release `json:"releases"`
}

// Release is a MusicBrainz release linked to an AcoustID recording.
type Release struct {
	ID string `json:"id"`
}

// Submission is a fingerprint and its optional MusicBrainz/text metadata.
type Submission struct {
	Fingerprint string
	Duration    int
	MBID        string
	Track       string
	Artist      string
	Album       string
	AlbumArtist string
	Year        int
	TrackNo     int
	DiscNo      int
	Bitrate     int
	FileFormat  string
}

// SubmitResponse is a response from the /submit endpoint.
type SubmitResponse struct {
	Status      string             `json:"status"`
	Error       *Error             `json:"error,omitempty"`
	Submissions []SubmissionResult `json:"submissions"`
}

// SubmissionResult describes one queued submission in a /submit response.
type SubmissionResult struct {
	Index  int    `json:"index"`
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

// UnmarshalJSON accepts both numeric and string indices. AcoustID's /submit
// response encodes index as a JSON string, even though it is a number.
func (r *SubmissionResult) UnmarshalJSON(data []byte) error {
	type plain SubmissionResult
	aux := struct {
		*plain
		Index json.RawMessage `json:"index"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(aux.Index) == 0 || string(aux.Index) == "null" {
		r.Index = 0
		return nil
	}
	var n int
	if err := json.Unmarshal(aux.Index, &n); err == nil {
		r.Index = n
		return nil
	}
	var s string
	if err := json.Unmarshal(aux.Index, &s); err != nil {
		return fmt.Errorf("decode submission index: %w", err)
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("decode submission index %q: %w", s, err)
	}
	r.Index = n
	return nil
}

// Lookup looks up a fingerprint with the given duration and meta fields.
func (c *Client) Lookup(ctx context.Context, fingerprint string, duration int, meta string) (*LookupResponse, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}

	form := url.Values{}
	form.Set("format", "json")
	form.Set("duration", strconv.Itoa(duration))
	form.Set("fingerprint", fingerprint)
	form.Set("meta", meta)

	var resp LookupResponse
	if err := c.postForm(ctx, "lookup", form, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "ok" {
		return nil, apiError(resp.Error, resp.Status)
	}
	return &resp, nil
}

// Submit queues one or more fingerprints for AcoustID import.
func (c *Client) Submit(ctx context.Context, submissions []Submission) (*SubmitResponse, error) {
	if c.APIKey == "" {
		return nil, ErrMissingAPIKey
	}
	if c.UserAPIKey == "" {
		return nil, ErrMissingUserKey
	}
	if len(submissions) == 0 {
		return &SubmitResponse{Status: "ok"}, nil
	}

	form := url.Values{}
	form.Set("format", "json")
	if c.ClientVersion != "" {
		form.Set("clientversion", c.ClientVersion)
	}
	batch := len(submissions) > 1
	for i, s := range submissions {
		if s.Fingerprint == "" || s.Duration <= 0 {
			return nil, fmt.Errorf("%w: index %d: fingerprint and duration are required", ErrInvalidSubmission, i)
		}
		suffix := ""
		if batch {
			suffix = "." + strconv.Itoa(i)
		}
		form.Set("duration"+suffix, strconv.Itoa(s.Duration))
		form.Set("fingerprint"+suffix, s.Fingerprint)
		setNonEmpty(form, "mbid"+suffix, s.MBID)
		setNonEmpty(form, "track"+suffix, s.Track)
		setNonEmpty(form, "artist"+suffix, s.Artist)
		setNonEmpty(form, "album"+suffix, s.Album)
		setNonEmpty(form, "albumartist"+suffix, s.AlbumArtist)
		if s.Year > 0 {
			form.Set("year"+suffix, strconv.Itoa(s.Year))
		}
		if s.TrackNo > 0 {
			form.Set("trackno"+suffix, strconv.Itoa(s.TrackNo))
		}
		if s.DiscNo > 0 {
			form.Set("discno"+suffix, strconv.Itoa(s.DiscNo))
		}
		if s.Bitrate > 0 {
			form.Set("bitrate"+suffix, strconv.Itoa(s.Bitrate))
		}
		setNonEmpty(form, "fileformat"+suffix, s.FileFormat)
	}

	var resp SubmitResponse
	if err := c.postForm(ctx, "submit", form, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "ok" {
		return nil, apiError(resp.Error, resp.Status)
	}
	return &resp, nil
}

func setNonEmpty(form url.Values, key, value string) {
	if value != "" {
		form.Set(key, value)
	}
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, dest any) error {
	// AcoustID lookups and submissions are duplicate-tolerant, so allow the
	// shared retry transport to replay this POST body on 429/503 responses.
	ctx = clientutil.WithRetryBodyReplay(ctx)

	if c.Limiter != nil {
		if err := c.Limiter.Wait(ctx); err != nil {
			return fmt.Errorf("wait for acoustid rate limit: %w", err)
		}
	}

	baseURL := c.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	u := strings.TrimRight(baseURL, "/") + "/" + endpoint

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.APIKey != "" {
		req.Header.Set("Acoustid-App-Key", c.APIKey)
	}
	if c.UserAPIKey != "" {
		req.Header.Set("Acoustid-User-Key", c.UserAPIKey)
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request acoustid: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return fmt.Errorf("acoustid returned non 2xx: %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("acoustid returned non 2xx: %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func apiError(apiErr *Error, status string) error {
	if apiErr != nil {
		return fmt.Errorf("acoustid error %d: %s", apiErr.Code, apiErr.Message)
	}
	return fmt.Errorf("acoustid status %q", status)
}
