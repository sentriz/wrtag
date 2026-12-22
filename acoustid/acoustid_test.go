package acoustid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookup(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/lookup", r.URL.Path)
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))
		if !assert.NoError(t, r.ParseForm()) {
			return
		}
		assert.Equal(t, "key", r.Form.Get("client"))
		assert.Equal(t, "123", r.Form.Get("duration"))
		assert.Equal(t, "FP1", r.Form.Get("fingerprint"))
		assert.Equal(t, "recordings releases", r.Form.Get("meta"))
		assert.Equal(t, "json", r.Form.Get("format"))

		_, _ = w.Write([]byte(`{
			"status": "ok",
			"results": [
				{
					"id": "acoustid-1",
					"score": 0.92,
					"recordings": [
						{
							"id": "rec-1",
							"releases": [{"id": "rel-1"}, {"id": "rel-2"}]
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		APIKey:     "key",
		HTTPClient: server.Client(),
	}
	resp, err := client.Lookup(context.Background(), "FP1", 123, "recordings releases")
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "acoustid-1", resp.Results[0].ID)
	assert.InDelta(t, 0.92, resp.Results[0].Score, 0)
	require.Len(t, resp.Results[0].Recordings, 1)
	assert.Equal(t, "rec-1", resp.Results[0].Recordings[0].ID)
	assert.Equal(t, []Release{{ID: "rel-1"}, {ID: "rel-2"}}, resp.Results[0].Recordings[0].Releases)
}

func TestLookupAPIError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"error","error":{"code":4,"message":"invalid fingerprint"}}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client()}
	_, err := client.Lookup(context.Background(), "FP1", 123, "recordings releases")
	require.ErrorContains(t, err, "invalid fingerprint")
}

func TestLookupHTTPError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client()}
	_, err := client.Lookup(context.Background(), "FP1", 123, "recordings releases")
	require.ErrorContains(t, err, "502")
}
