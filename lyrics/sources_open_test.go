package lyrics_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/lyrics"
	"golang.org/x/time/rate"
)

func serve(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	mux := http.NewServeMux()
	for pattern, h := range routes {
		mux.HandleFunc(pattern, h)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestLRCRed(t *testing.T) {
	t.Parallel()

	base := serve(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /search.json": func(w http.ResponseWriter, r *http.Request) {
			// the apostrophe is dropped from the query
			if r.URL.Query().Get("q") != "Artist Dont Stop" {
				_, _ = w.Write([]byte(`{"hits":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"hits":[
				{"isrc":"WRONGLEN","artist":"Artist","duration":300},
				{"isrc":"OTHERART","artist":"Someone","duration":200},
				{"isrc":"GOOD","artist":"Artist feat. X","duration":201.5}]}`))
		},
		"GET /s/GOOD.lrc": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("[00:01.00] Line 1"))
		},
	})
	src := lyrics.LRCRed{BaseURL: base, HTTPClient: http.DefaultClient, Limiter: rate.NewLimiter(rate.Inf, 0)}

	resp, err := src.Search(t.Context(), "Artist", "Don't Stop", 200*time.Second)
	require.NoError(t, err)
	assert.Equal(t, "[00:01.00] Line 1", resp)

	_, err = src.Search(t.Context(), "Artist", "Missing", 200*time.Second)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
}

func TestLrcmux(t *testing.T) {
	t.Parallel()

	base := serve(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /get": func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("title") {
			case "Synced":
				_, _ = w.Write([]byte(`{"meta":{"level":"line","source":{"id":"lrclib"}},"lines":[{"text":"Line 1","start":1000},{"text":"Line 2","start":83456}]}`))
			case "Plain":
				_, _ = w.Write([]byte(`{"meta":{"level":"none","source":{"id":"genius"}},"lines":[{"text":"Line 1"},{"text":"Line 2"}]}`))
			case "Instrumental":
				_, _ = w.Write([]byte(`{"meta":{"level":"none","instrumental":true,"source":{"id":"deezer"}},"lines":[]}`))
			case "Foreign":
				_, _ = w.Write([]byte(`{"meta":{"level":"line","source":{"id":"apple"}},"lines":[{"text":"x","start":0}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		},
	})
	src := lyrics.Lrcmux{BaseURL: base, HTTPClient: http.DefaultClient, Limiter: rate.NewLimiter(rate.Inf, 0)}

	resp, err := src.Search(t.Context(), "Artist", "Synced", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, "[00:01.00] Line 1\n[01:23.46] Line 2", resp)

	resp, err = src.Search(t.Context(), "Artist", "Plain", 0)
	require.NoError(t, err)
	assert.Equal(t, "Line 1\nLine 2", resp)

	resp, err = src.Search(t.Context(), "Artist", "Instrumental", 0)
	require.NoError(t, err)
	assert.Empty(t, resp)

	_, err = src.Search(t.Context(), "Artist", "Foreign", 0)
	require.Error(t, err)

	_, err = src.Search(t.Context(), "Artist", "Missing", 0)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
}

func TestUnison(t *testing.T) {
	t.Parallel()

	base := serve(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET /lyrics": func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("song") {
			case "Synced":
				_, _ = w.Write([]byte(`{"data":{"format":"lrc","syncType":"linesync","lyrics":"[00:01.00] Line 1"}}`))
			case "Ttml":
				_, _ = w.Write([]byte(`{"data":{"format":"ttml","syncType":"richsync","lyrics":"<tt/>"}}`))
			case "Broken":
				_, _ = w.Write([]byte(`{"error":"bad request","code":"BAD","hint":"x"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		},
	})
	src := lyrics.Unison{BaseURL: base, HTTPClient: http.DefaultClient, Limiter: rate.NewLimiter(rate.Inf, 0)}

	resp, err := src.Search(t.Context(), "Artist", "Synced", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, "[00:01.00] Line 1", resp)

	_, err = src.Search(t.Context(), "Artist", "Ttml", 0)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)

	_, err = src.Search(t.Context(), "Artist", "Broken", 0)
	require.Error(t, err)

	_, err = src.Search(t.Context(), "Artist", "Missing", 0)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
}
