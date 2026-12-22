package musicbrainz

import (
	"crypto/md5" //nolint:gosec // MusicBrainz HTTP Digest auth uses MD5
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

const (
	testRealm   = "musicbrainz.org"
	testNonce   = "test-nonce"
	testOpaque  = "test-opaque"
	testUser    = "alice"
	testPass    = "secret"
	testCollID  = "11111111-1111-1111-1111-111111111111"
	testRelease = "22222222-2222-2222-2222-222222222222"
)

func TestUserClientDigestAuth(t *testing.T) {
	t.Parallel()

	var authHeaders []string
	var attempts int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		attempts++
		auth := r.Header.Get("Authorization")
		if auth == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth", algorithm=MD5, opaque="test-opaque"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		authHeaders = append(authHeaders, auth)
		verifyDigest(t, r, auth)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"collections": []map[string]any{
				{"id": testCollID, "name": "My Collection", "entity-type": "release", "count": 1},
			},
		})
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	collections, err := client.Collections(t.Context())
	require.NoError(t, err)
	assert.Len(t, collections, 1)
	assert.Equal(t, testCollID, collections[0].ID)
	assert.Equal(t, 2, attempts)
	assert.Len(t, authHeaders, 1)
	assert.True(t, strings.HasPrefix(authHeaders[0], "Digest "))
}

func TestUserClientDigestAuthFailure(t *testing.T) {
	t.Parallel()

	var attempts int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		mu.Unlock()
		w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth", algorithm=MD5`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	_, err := client.Collections(t.Context())
	require.Error(t, err)
	assert.ErrorIs(t, err, StatusError(http.StatusUnauthorized))
	assert.Equal(t, 2, attempts)
}

func TestResolveReleaseCollection(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"collections": []map[string]any{
				{"id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "entity-type": "artist"},
				{"id": testCollID, "entity-type": "release", "name": "Releases"},
			},
		})
	}))
	defer srv.Close()
	client := newTestUserClient(srv.URL)

	id, err := client.ResolveReleaseCollection(t.Context(), testCollID)
	require.NoError(t, err)
	assert.Equal(t, testCollID, id)

	id, err = client.ResolveReleaseCollection(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, testCollID, id)

	_, err = client.ResolveReleaseCollection(t.Context(), "not-a-uuid")
	require.Error(t, err)
}

func TestResolveReleaseCollectionNotFound(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"collections": []map[string]any{
				{"id": testCollID, "entity-type": "artist"},
			},
		})
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	_, err := client.ResolveReleaseCollection(t.Context(), "")
	require.Error(t, err)
}

func TestCollectionReleasesPaged(t *testing.T) {
	t.Parallel()

	releaseIDs := make([]string, 0, 101)
	for i := range 101 {
		releaseIDs = append(releaseIDs, fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
	}

	var offsets []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		assert.Equal(t, "/ws/2/collection/"+testCollID+"/releases", r.URL.Path)
		assert.Equal(t, "100", r.URL.Query().Get("limit"))
		assert.Equal(t, "json", r.URL.Query().Get("fmt"))

		mu.Lock()
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		mu.Unlock()

		start, end := 0, 100
		switch offset {
		case "0":
			start, end = 0, 100
		case "100":
			start, end = 100, 101
		}
		page := make([]map[string]any, 0, end-start)
		for _, id := range releaseIDs[start:end] {
			page = append(page, map[string]any{"id": id})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"releases":      page,
			"count":         len(releaseIDs),
			"release-count": len(releaseIDs),
		})
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	ids, err := client.CollectionReleases(t.Context(), testCollID)
	require.NoError(t, err)
	assert.Equal(t, releaseIDs, ids)
	assert.Equal(t, []string{"0", "100"}, offsets)
}

func TestCollectionReleasesStopsOnShortPage(t *testing.T) {
	t.Parallel()

	var offsets []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="musicbrainz.org", nonce="test-nonce", qop="auth"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		verifyDigest(t, r, r.Header.Get("Authorization"))
		mu.Lock()
		offsets = append(offsets, r.URL.Query().Get("offset"))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"releases": []map[string]any{
				{"id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"},
				{"id": "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"},
			},
		})
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	ids, err := client.CollectionReleases(t.Context(), testCollID)
	require.NoError(t, err)
	assert.Equal(t, []string{"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"}, ids)
	assert.Equal(t, []string{"0"}, offsets)
}

func TestCollectionReleasesInvalidID(t *testing.T) {
	t.Parallel()

	client := newTestUserClient("http://127.0.0.1:1")
	_, err := client.CollectionReleases(t.Context(), "nope")
	require.Error(t, err)
	require.Error(t, client.AddCollectionReleases(t.Context(), "nope", []string{testRelease}))
	require.Error(t, client.AddCollectionReleases(t.Context(), testCollID, []string{"nope"}))
}

func TestAddAndRemoveCollectionReleasesChunked(t *testing.T) {
	t.Parallel()

	releaseIDs := make([]string, 0, 201)
	for i := range 201 {
		releaseIDs = append(releaseIDs, fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
	}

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
		verifyDigest(t, r, r.Header.Get("Authorization"))
		mu.Lock()
		requests = append(requests, request{method: r.Method, path: r.URL.Path})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := newTestUserClient(srv.URL)
	require.NoError(t, client.AddCollectionReleases(t.Context(), testCollID, releaseIDs))

	require.Len(t, requests, 2)
	assert.Equal(t, http.MethodPut, requests[0].method)
	assert.Equal(t, "/ws/2/collection/"+testCollID+"/releases/"+strings.Join(releaseIDs[:200], ";"), requests[0].path)
	assert.Equal(t, http.MethodPut, requests[1].method)
	assert.Equal(t, "/ws/2/collection/"+testCollID+"/releases/"+releaseIDs[200], requests[1].path)

	requests = nil
	require.NoError(t, client.RemoveCollectionReleases(t.Context(), testCollID, []string{releaseIDs[0], releaseIDs[1], releaseIDs[0]}))
	require.Len(t, requests, 1)
	assert.Equal(t, http.MethodDelete, requests[0].method)
	assert.Equal(t, "/ws/2/collection/"+testCollID+"/releases/"+releaseIDs[0]+";"+releaseIDs[1], requests[0].path)
}

func TestUserClientValidation(t *testing.T) {
	t.Parallel()

	_, err := (&UserClient{Username: "u", Password: "p"}).Collections(t.Context())
	require.Error(t, err)

	_, err = (&UserClient{BaseURL: "http://example.com", Password: "p"}).Collections(t.Context())
	require.Error(t, err)

	_, err = (&UserClient{BaseURL: "http://example.com", Username: "u"}).Collections(t.Context())
	require.Error(t, err)
}

func newTestUserClient(baseURL string) *UserClient {
	return &UserClient{
		BaseURL:    baseURL + "/ws/2/",
		HTTPClient: http.DefaultClient,
		Limiter:    rate.NewLimiter(rate.Inf, 0),
		Username:   testUser,
		Password:   testPass,
	}
}

func verifyDigest(t *testing.T, r *http.Request, auth string) {
	t.Helper()

	params, err := parseDigestChallenge(auth)
	require.NoError(t, err)
	assert.Equal(t, testUser, params["username"])
	assert.Equal(t, testRealm, params["realm"])
	assert.Equal(t, r.URL.RequestURI(), params["uri"])
	assert.Equal(t, "auth", params["qop"])
	assert.Equal(t, "00000001", params["nc"])
	assert.NotEmpty(t, params["cnonce"])

	ha1 := testMD5(testUser + ":" + testRealm + ":" + testPass)
	ha2 := testMD5(r.Method + ":" + r.URL.RequestURI())
	expected := testMD5(ha1 + ":" + params["nonce"] + ":" + params["nc"] + ":" + params["cnonce"] + ":" + params["qop"] + ":" + ha2)
	assert.Equal(t, expected, params["response"])
}

func testMD5(s string) string {
	sum := md5.Sum([]byte(s)) //nolint:gosec // MusicBrainz HTTP Digest auth uses MD5
	return hex.EncodeToString(sum[:])
}
