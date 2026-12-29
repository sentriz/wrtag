package acoustid

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/clientutil"
)

func TestLookup(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/lookup", r.URL.Path)
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))
		assert.Equal(t, "key", r.Header.Get("Acoustid-App-Key"))
		assert.Equal(t, "user-key", r.Header.Get("Acoustid-User-Key"))
		if !assert.NoError(t, r.ParseForm()) {
			return
		}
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
		UserAPIKey: "user-key",
		HTTPClient: server.Client(),
	}
	resp, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "acoustid-1", resp.Results[0].ID)
	assert.InDelta(t, 0.92, resp.Results[0].Score, 0)
	require.Len(t, resp.Results[0].Recordings, 1)
	assert.Equal(t, "rec-1", resp.Results[0].Recordings[0].ID)
	assert.Equal(t, []Release{{ID: "rel-1"}, {ID: "rel-2"}}, resp.Results[0].Recordings[0].Releases)
}

func TestLookupRetriesPOST(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !assert.NoError(t, r.ParseForm()) {
			http.Error(w, "parse form", http.StatusBadRequest)
			return
		}
		assert.Equal(t, "FP1", r.Form.Get("fingerprint"))
		assert.Equal(t, "123", r.Form.Get("duration"))

		switch attempts.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			_, _ = w.Write([]byte(`{"status":"ok","results":[{"id":"acoustid-1","score":0.9,"recordings":[]}]}`))
		}
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		APIKey:     "key",
		HTTPClient: clientutil.Wrap(server.Client(), clientutil.WithRetry(5)),
	}
	resp, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "acoustid-1", resp.Results[0].ID)
	assert.Equal(t, int32(3), attempts.Load())
}

func TestLookupAPIError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"error","error":{"code":4,"message":"invalid fingerprint"}}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client()}
	_, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.ErrorContains(t, err, "invalid fingerprint")
}

func TestLookupHTTPError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"code":2,"message":"upstream failed"}}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client()}
	_, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.ErrorContains(t, err, "502")
	require.ErrorContains(t, err, "upstream failed")
}

func TestLookupRequiresAPIKey(t *testing.T) {
	t.Parallel()

	client := &Client{}
	_, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.ErrorIs(t, err, ErrMissingAPIKey)
}

func TestLookupSendsOptionalUserKey(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Acoustid-User-Key"))
		_, _ = w.Write([]byte(`{"status":"ok","results":[]}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, APIKey: "key", HTTPClient: server.Client()}
	_, err := client.Lookup(t.Context(), "FP1", 123, "recordings releases")
	require.NoError(t, err)
}

func TestSubmitSingle(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/submit", r.URL.Path)
		assert.Equal(t, "app-key", r.Header.Get("Acoustid-App-Key"))
		assert.Equal(t, "user-key", r.Header.Get("Acoustid-User-Key"))
		if !assert.NoError(t, r.ParseForm()) {
			http.Error(w, "parse form", http.StatusBadRequest)
			return
		}
		assert.Equal(t, "json", r.Form.Get("format"))
		assert.Equal(t, "1.2.3", r.Form.Get("clientversion"))
		assert.Equal(t, "641", r.Form.Get("duration"))
		assert.Empty(t, r.Form.Get("duration.0"))
		assert.Equal(t, "FP1", r.Form.Get("fingerprint"))
		assert.Equal(t, "rec-1", r.Form.Get("mbid"))
		assert.Equal(t, "Track 1", r.Form.Get("track"))
		assert.Equal(t, "Artist 1", r.Form.Get("artist"))
		assert.Equal(t, "Album 1", r.Form.Get("album"))
		assert.Equal(t, "Album Artist", r.Form.Get("albumartist"))
		assert.Equal(t, "2019", r.Form.Get("year"))
		assert.Equal(t, "1", r.Form.Get("trackno"))
		assert.Equal(t, "2", r.Form.Get("discno"))
		assert.Equal(t, "FLAC", r.Form.Get("fileformat"))

		_, _ = w.Write([]byte(`{"status":"ok","submissions":[{"id":123456789,"status":"pending"}]}`))
	}))
	defer server.Close()

	client := &Client{
		BaseURL:       server.URL,
		APIKey:        "app-key",
		UserAPIKey:    "user-key",
		ClientVersion: "1.2.3",
		HTTPClient:    server.Client(),
	}
	resp, err := client.Submit(t.Context(), []Submission{{
		Fingerprint: "FP1",
		Duration:    641,
		MBID:        "rec-1",
		Track:       "Track 1",
		Artist:      "Artist 1",
		Album:       "Album 1",
		AlbumArtist: "Album Artist",
		Year:        2019,
		TrackNo:     1,
		DiscNo:      2,
		FileFormat:  "FLAC",
	}})
	require.NoError(t, err)
	require.Len(t, resp.Submissions, 1)
	assert.Equal(t, 0, resp.Submissions[0].Index)
	assert.Equal(t, int64(123456789), resp.Submissions[0].ID)
	assert.Equal(t, "pending", resp.Submissions[0].Status)
}

func TestSubmitBatch(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/submit", r.URL.Path)
		if !assert.NoError(t, r.ParseForm()) {
			http.Error(w, "parse form", http.StatusBadRequest)
			return
		}
		assert.Equal(t, "641", r.Form.Get("duration.0"))
		assert.Equal(t, "FP1", r.Form.Get("fingerprint.0"))
		assert.Equal(t, "rec-1", r.Form.Get("mbid.0"))
		assert.Equal(t, "123", r.Form.Get("duration.1"))
		assert.Equal(t, "FP2", r.Form.Get("fingerprint.1"))
		assert.Empty(t, r.Form.Get("mbid.1"))
		assert.Equal(t, "Track 2", r.Form.Get("track.1"))
		assert.Empty(t, r.Form.Get("duration"))

		_, _ = w.Write([]byte(`{"status":"ok","submissions":[{"index":"0","id":1,"status":"pending"},{"index":"1","id":2,"status":"pending"}]}`))
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		APIKey:     "app-key",
		UserAPIKey: "user-key",
		HTTPClient: server.Client(),
	}
	resp, err := client.Submit(t.Context(), []Submission{
		{Fingerprint: "FP1", Duration: 641, MBID: "rec-1"},
		{Fingerprint: "FP2", Duration: 123, Track: "Track 2"},
	})
	require.NoError(t, err)
	require.Len(t, resp.Submissions, 2)
	assert.Equal(t, 0, resp.Submissions[0].Index)
	assert.Equal(t, 1, resp.Submissions[1].Index)
}

func TestSubmitRetriesPOST(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !assert.NoError(t, r.ParseForm()) {
			http.Error(w, "parse form", http.StatusBadRequest)
			return
		}
		assert.Equal(t, "FP1", r.Form.Get("fingerprint"))
		assert.Equal(t, "123", r.Form.Get("duration"))

		switch attempts.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			_, _ = w.Write([]byte(`{"status":"ok","submissions":[{"id":1,"status":"pending"}]}`))
		}
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		APIKey:     "app-key",
		UserAPIKey: "user-key",
		HTTPClient: clientutil.Wrap(server.Client(), clientutil.WithRetry(5)),
	}
	resp, err := client.Submit(t.Context(), []Submission{{Fingerprint: "FP1", Duration: 123}})
	require.NoError(t, err)
	require.Len(t, resp.Submissions, 1)
	assert.Equal(t, int32(2), attempts.Load())
}

func TestSubmitRequiresKeys(t *testing.T) {
	t.Parallel()

	client := &Client{}
	_, err := client.Submit(t.Context(), []Submission{{Fingerprint: "FP1", Duration: 1}})
	require.ErrorIs(t, err, ErrMissingAPIKey)

	client.APIKey = "app-key"
	_, err = client.Submit(t.Context(), []Submission{{Fingerprint: "FP1", Duration: 1}})
	require.ErrorIs(t, err, ErrMissingUserKey)

	client.UserAPIKey = "user-key"
	_, err = client.Submit(t.Context(), []Submission{{Fingerprint: "", Duration: 1}})
	require.ErrorIs(t, err, ErrInvalidSubmission)
}
