package mbcollection

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
	"golang.org/x/time/rate"
)

const (
	collectionID = "11111111-1111-1111-1111-111111111111"
	releaseID1   = "22222222-2222-2222-2222-222222222222"
	releaseID2   = "33333333-3333-3333-3333-333333333333"
)

func TestProcessReleaseAndFlush(t *testing.T) {
	t.Parallel()

	type request struct {
		method string
		path   string
	}
	var requests []request
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		requests = append(requests, request{method: r.Method, path: r.URL.Path})
		mu.Unlock()
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{"releases": []any{}})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	addn, err := NewMusicBrainzCollectionAddon("")
	require.NoError(t, err)
	addn.Configure(addon.Services{
		MusicBrainz: &musicbrainz.UserClient{
			BaseURL:    srv.URL + "/ws/2/",
			HTTPClient: srv.Client(),
			Limiter:    rate.NewLimiter(rate.Inf, 0),
			Username:   "alice",
			Password:   "secret",
		},
		MusicBrainzCollection: ptr(collectionID),
	})

	path1 := newTaggedFile(t, releaseID1)
	path2 := newTaggedFile(t, releaseID2)
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{path1}))
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{path2}))
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{path1}))
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{newTaggedFile(t, "")}))

	require.Len(t, requests, 0)
	require.NoError(t, addn.Flush(t.Context()))

	require.Len(t, requests, 1)
	assert.Equal(t, http.MethodPut, requests[0].method)
	assert.Equal(t, "/ws/2/collection/"+collectionID+"/releases/"+releaseID1+";"+releaseID2, requests[0].path)

	require.NoError(t, addn.Flush(t.Context()))
	assert.Len(t, requests, 1)
}

func TestFlushDiscoversDefaultCollection(t *testing.T) {
	t.Parallel()

	var editedPath string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			assert.Equal(t, "/ws/2/collection", r.URL.Path)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"collections": []map[string]any{
					{"id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "entity-type": "artist"},
					{"id": collectionID, "entity-type": "release"},
				},
			})
			return
		}
		mu.Lock()
		editedPath = r.URL.Path
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	addn, err := NewMusicBrainzCollectionAddon("")
	require.NoError(t, err)
	addn.Configure(addon.Services{
		MusicBrainz: &musicbrainz.UserClient{
			BaseURL:    srv.URL + "/ws/2/",
			HTTPClient: srv.Client(),
			Limiter:    rate.NewLimiter(rate.Inf, 0),
			Username:   "alice",
			Password:   "secret",
		},
		MusicBrainzCollection: ptr(""),
	})
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{newTaggedFile(t, releaseID1)}))
	require.NoError(t, addn.Flush(t.Context()))

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, "/ws/2/collection/"+collectionID+"/releases/"+releaseID1, editedPath)
}

func TestProcessReleaseErrorsAndNotConfigured(t *testing.T) {
	t.Parallel()

	addn, err := NewMusicBrainzCollectionAddon("")
	require.NoError(t, err)
	require.NoError(t, addn.ProcessRelease(t.Context(), "", nil))
	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{newTaggedFile(t, "")}))
	require.Error(t, addn.ProcessRelease(t.Context(), "", []string{newTaggedFile(t, "not-a-uuid")}))

	require.NoError(t, addn.ProcessRelease(t.Context(), "", []string{newTaggedFile(t, releaseID1)}))
	require.Error(t, addn.Flush(t.Context()))

	_, err = NewMusicBrainzCollectionAddon("unexpected")
	require.Error(t, err)
}

func newTaggedFile(t *testing.T, releaseID string) string {
	t.Helper()

	data, err := os.ReadFile("../../cmd/wrtag/testdata/empty.flac")
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "track.flac")
	require.NoError(t, os.WriteFile(path, data, 0o644))
	if releaseID == "" {
		return path
	}

	tg := map[string][]string{}
	normtag.Set(tg, normtag.MusicBrainzReleaseID, releaseID)
	require.NoError(t, tags.WriteTags(path, tg, tags.Clear))
	return path
}

func ptr[T any](v T) *T { return &v }
