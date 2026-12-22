// Package acoustid provides an HTTP client for the AcoustID web service.
package acoustid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const DefaultBaseURL = "https://api.acoustid.org/v2/"

// Client makes AcoustID API requests.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// LookupResponse is a response from the /lookup endpoint.
type LookupResponse struct {
	Status  string         `json:"status"`
	Error   *Error         `json:"error,omitempty"`
	Results []LookupResult `json:"results"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type LookupResult struct {
	ID         string      `json:"id"`
	Score      float64     `json:"score"`
	Recordings []Recording `json:"recordings"`
}

type Recording struct {
	ID       string    `json:"id"`
	Releases []Release `json:"releases"`
}

type Release struct {
	ID string `json:"id"`
}

// Lookup looks up a fingerprint with the given duration and meta fields.
func (c *Client) Lookup(ctx context.Context, fingerprint string, duration int, meta string) (*LookupResponse, error) {
	form := url.Values{}
	form.Set("format", "json")
	form.Set("client", c.APIKey)
	form.Set("duration", strconv.Itoa(duration))
	form.Set("fingerprint", fingerprint)
	form.Set("meta", meta)

	var resp LookupResponse
	if err := c.post(ctx, "lookup", form, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "ok" {
		if resp.Error != nil {
			return nil, fmt.Errorf("acoustid lookup error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("acoustid lookup status %q", resp.Status)
	}
	return &resp, nil
}

func (c *Client) post(ctx context.Context, endpoint string, form url.Values, dest any) error {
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
		_, _ = io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("acoustid returned non 2xx: %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
