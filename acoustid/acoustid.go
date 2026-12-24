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

var ErrMissingAPIKey = errors.New("acoustid application API key is not configured")

// Client makes AcoustID API requests.
type Client struct {
	BaseURL string
	APIKey  string
	// UserAPIKey is sent as the Acoustid-User-Key header when set. AcoustID
	// will require it for lookups starting 2027-01-01.
	UserAPIKey string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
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

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, dest any) error {
	// AcoustID lookups are idempotent and duplicate-tolerant, so allow the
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
