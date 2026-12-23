package chroma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/chromaprint"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

func TestNewChromaAddonRejectsOptions(t *testing.T) {
	t.Parallel()

	_, err := NewChromaAddon("force")
	require.Error(t, err)
}

func TestConsensusReleaseIDs(t *testing.T) {
	t.Parallel()

	matches := []trackMatch{
		{releaseIDs: []string{"rel-60", "rel-80"}},
		{releaseIDs: []string{"rel-60", "rel-80"}},
		{releaseIDs: []string{"rel-60", "rel-80"}},
		{releaseIDs: []string{"rel-80"}},
		{releaseIDs: []string{"rel-other"}},
	}
	// 3/5 = 0.6 is not strictly greater than the 0.6 threshold, 4/5 is.
	assert.Equal(t, []string{"rel-80"}, consensusReleaseIDs(matches, commonReleaseThreshold, maxCandidateReleases))

	twoOfThree := []trackMatch{
		{releaseIDs: []string{"rel-a", "rel-b"}},
		{releaseIDs: []string{"rel-a"}},
		{releaseIDs: []string{}},
	}
	assert.Equal(t, []string{"rel-a"}, consensusReleaseIDs(twoOfThree, commonReleaseThreshold, maxCandidateReleases))

	many := []trackMatch{{releaseIDs: []string{"r1", "r2", "r3", "r4", "r5", "r6"}}}
	assert.Equal(t, []string{"r1", "r2", "r3", "r4", "r5"}, consensusReleaseIDs(many, commonReleaseThreshold, maxCandidateReleases))
}

func TestCandidateReleases(t *testing.T) {
	outputs := map[string]chromaprint.Fingerprint{
		"track1.flac": {Duration: 100, Fingerprint: "FP1"},
		"track2.flac": {Duration: 101, Fingerprint: "FP2"},
		"track3.flac": {Duration: 102, Fingerprint: "FP3"},
	}
	fpcalcLog := setupFakeFpcalc(t, outputs)

	acoustidServer, lookups := startAcoustIDServer(t, map[string]acoustid.LookupResponse{
		"FP1": lookupResponse("ac-1", 0.9, acoustid.Recording{
			ID:       "rec-1",
			Releases: []acoustid.Release{{ID: "rel-a"}, {ID: "rel-b"}},
		}),
		"FP2": lookupResponse("ac-2", 0.8, acoustid.Recording{
			ID:       "rec-2",
			Releases: []acoustid.Release{{ID: "rel-a"}},
		}),
		// Score below 0.5 is ignored.
		"FP3": lookupResponse("ac-3", 0.4, acoustid.Recording{
			ID:       "rec-3",
			Releases: []acoustid.Release{{ID: "rel-low-score"}},
		}),
	})

	mbServer, mbRequests := startMBServer(t, map[string]musicbrainz.Release{
		"rel-a": testMBRelease("rel-a", "rec-1", "rec-2", "rec-3"),
	})

	chroma := newTestChromaAddon(t, acoustidServer, mbServer)
	release := &addon.Release{
		Dir: "/music",
		Tracks: []addon.Track{
			{SourcePath: "/music/track1.flac"},
			{SourcePath: "/music/track2.flac"},
			{SourcePath: "/music/track3.flac"},
		},
	}

	candidates, err := chroma.CandidateReleases(context.Background(), release, musicbrainz.ReleaseQuery{}, mbClientFor(mbServer))
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, "rel-a", candidates[0].Release.ID)
	assert.Equal(t, [][]string{{"rec-1"}, {"rec-2"}, nil}, candidates[0].TrackRecordingIDs)

	assert.Equal(t, int64(3), lookups.Load())
	assert.Equal(t, []string{"/release/rel-a"}, mbRequests.list())
	assert.Len(t, readLines(t, fpcalcLog), 3)
}

func TestFingerprintCacheAvoidsDoubleFingerprinting(t *testing.T) {
	outputs := map[string]chromaprint.Fingerprint{
		"track1.flac": {Duration: 100, Fingerprint: "FP1"},
		"track2.flac": {Duration: 101, Fingerprint: "FP2"},
	}
	fpcalcLog := setupFakeFpcalc(t, outputs)

	acoustidServer, lookups := startAcoustIDServer(t, map[string]acoustid.LookupResponse{
		"FP1": lookupResponse("ac-1", 0.9, acoustid.Recording{
			ID:       "rec-1",
			Releases: []acoustid.Release{{ID: "rel-a"}},
		}),
		"FP2": lookupResponse("ac-2", 0.9, acoustid.Recording{
			ID:       "rec-2",
			Releases: []acoustid.Release{{ID: "rel-a"}},
		}),
	})
	mbServer, _ := startMBServer(t, map[string]musicbrainz.Release{
		"rel-a": testMBRelease("rel-a", "rec-1", "rec-2"),
	})

	srcDir := t.TempDir()
	dstDir := t.TempDir()
	var tracks []addon.Track
	for _, name := range []string{"track1.flac", "track2.flac"} {
		srcPath := filepath.Join(srcDir, name)
		dstPath := filepath.Join(dstDir, name)
		copyEmptyFLAC(t, srcPath)
		copyEmptyFLAC(t, dstPath)
		tracks = append(tracks, addon.Track{SourcePath: srcPath, DestPath: dstPath})
	}
	release := &addon.Release{Dir: srcDir, Tracks: tracks}

	chroma := newTestChromaAddon(t, acoustidServer, mbServer)
	candidates, err := chroma.CandidateReleases(context.Background(), release, musicbrainz.ReleaseQuery{}, mbClientFor(mbServer))
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Len(t, readLines(t, fpcalcLog), 2)
	require.Equal(t, int64(2), lookups.Load())

	require.NoError(t, chroma.ProcessReleaseContext(context.Background(), release, ""))

	// Both fingerprinting and the AcoustID lookup are served from the in-memory cache.
	assert.Len(t, readLines(t, fpcalcLog), 2)
	assert.Equal(t, int64(2), lookups.Load())

	for i, track := range release.Tracks {
		got, err := tags.ReadTags(track.DestPath)
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("FP%d", i+1), normtag.Get(got, normtag.AcoustIDFingerprint))
		assert.Equal(t, fmt.Sprintf("ac-%d", i+1), normtag.Get(got, normtag.AcoustIDID))
	}
}

func TestProcessReleaseContextWithoutLookupWritesFingerprint(t *testing.T) {
	outputs := map[string]chromaprint.Fingerprint{
		"track1.flac": {Duration: 100, Fingerprint: "FP1"},
	}
	setupFakeFpcalc(t, outputs)

	dstPath := filepath.Join(t.TempDir(), "track1.flac")
	copyEmptyFLAC(t, dstPath)

	chroma := &ChromaAddon{
		client: &acoustid.Client{},
		cache:  map[string]trackMatch{},
	}
	release := &addon.Release{Tracks: []addon.Track{{SourcePath: "/music/track1.flac", DestPath: dstPath}}}
	require.NoError(t, chroma.ProcessReleaseContext(context.Background(), release, ""))

	got, err := tags.ReadTags(dstPath)
	require.NoError(t, err)
	assert.Equal(t, "FP1", normtag.Get(got, normtag.AcoustIDFingerprint))
	assert.Empty(t, normtag.Get(got, normtag.AcoustIDID))
}

func TestProcessReleaseContextSubmitsUnknownFingerprint(t *testing.T) {
	outputs := map[string]chromaprint.Fingerprint{
		"track1.flac": {Duration: 100, Fingerprint: "FP1"},
		"track2.flac": {Duration: 101, Fingerprint: "FP2"},
	}
	setupFakeFpcalc(t, outputs)

	var mu sync.Mutex
	var submitForms []url.Values
	var submitKeys []string
	acoustidServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lookup":
			if err := json.NewEncoder(w).Encode(acoustid.LookupResponse{Status: "ok"}); err != nil {
				t.Errorf("encode lookup response: %v", err)
			}
		case "/submit":
			require.NoError(t, r.ParseForm())
			mu.Lock()
			submitForms = append(submitForms, r.Form)
			submitKeys = append(submitKeys, r.Header.Get("Acoustid-App-Key")+"/"+r.Header.Get("Acoustid-User-Key"))
			mu.Unlock()
			if err := json.NewEncoder(w).Encode(acoustid.SubmitResponse{
				Status:      "ok",
				Submissions: []acoustid.SubmissionResult{{ID: 1, Status: "pending"}, {ID: 2, Status: "pending"}},
			}); err != nil {
				t.Errorf("encode submit response: %v", err)
			}
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(acoustidServer.Close)

	srcDir := t.TempDir()
	dstDir := t.TempDir()
	var tracks []addon.Track
	for i, name := range []string{"track1.flac", "track2.flac"} {
		dstPath := filepath.Join(dstDir, name)
		copyEmptyFLAC(t, dstPath)
		require.NoError(t, tags.WriteTags(dstPath, map[string][]string{
			normtag.MusicBrainzRecordingID: {fmt.Sprintf("rec-%d", i+1)},
			normtag.Title:                  {fmt.Sprintf("Title %d", i+1)},
			normtag.Artist:                 {"Artist"},
			normtag.Album:                  {"Album"},
			normtag.AlbumArtist:            {"Album Artist"},
			normtag.Date:                   {"2019-05-17"},
			normtag.TrackNumber:            {fmt.Sprintf("%d/2", i+1)},
			normtag.DiscNumber:             {"1/1"},
		}, 0))
		tracks = append(tracks, addon.Track{
			SourcePath: filepath.Join(srcDir, name),
			DestPath:   dstPath,
		})
	}

	chroma, err := NewChromaAddon("submit")
	require.NoError(t, err)
	chroma.Configure(addon.Config{AcoustIDAPIKey: "app-key", AcoustIDUserAPIKey: "user-key"})
	chroma.client.BaseURL = acoustidServer.URL
	chroma.client.HTTPClient = acoustidServer.Client()
	chroma.client.Limiter = rate.NewLimiter(rate.Inf, 1)

	release := &addon.Release{Dir: srcDir, Tracks: tracks}
	require.NoError(t, chroma.ProcessReleaseContext(context.Background(), release, ""))

	mu.Lock()
	require.Len(t, submitForms, 1)
	form := submitForms[0]
	keys := slices.Clone(submitKeys)
	mu.Unlock()
	assert.Equal(t, []string{"app-key/user-key"}, keys)
	assert.Equal(t, "json", form.Get("format"))
	assert.Equal(t, "100", form.Get("duration.0"))
	assert.Equal(t, "FP1", form.Get("fingerprint.0"))
	assert.Equal(t, "rec-1", form.Get("mbid.0"))
	assert.Equal(t, "Title 1", form.Get("track.0"))
	assert.Equal(t, "Artist", form.Get("artist.0"))
	assert.Equal(t, "Album", form.Get("album.0"))
	assert.Equal(t, "Album Artist", form.Get("albumartist.0"))
	assert.Equal(t, "2019", form.Get("year.0"))
	assert.Equal(t, "1", form.Get("trackno.0"))
	assert.Equal(t, "1", form.Get("discno.0"))
	assert.Equal(t, "FLAC", form.Get("fileformat.0"))
	assert.Equal(t, "101", form.Get("duration.1"))
	assert.Equal(t, "FP2", form.Get("fingerprint.1"))
	assert.Equal(t, "rec-2", form.Get("mbid.1"))
	assert.Empty(t, form.Get("duration"))

	for i, track := range tracks {
		got, err := tags.ReadTags(track.DestPath)
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("FP%d", i+1), normtag.Get(got, normtag.AcoustIDFingerprint))
		assert.Empty(t, normtag.Get(got, normtag.AcoustIDID))
	}

	// Already fingerprinted files are not submitted again on a later sync.
	require.NoError(t, chroma.ProcessReleaseContext(context.Background(), release, ""))
	mu.Lock()
	assert.Len(t, submitForms, 1)
	mu.Unlock()
}

func newTestChromaAddon(t *testing.T, acoustidServer, mbServer *httptest.Server) *ChromaAddon {
	t.Helper()

	chroma, err := NewChromaAddon("")
	require.NoError(t, err)
	chroma.Configure(addon.Config{AcoustIDAPIKey: "test-key", AcoustIDUserAPIKey: "test-user-key"})
	chroma.client.BaseURL = acoustidServer.URL
	chroma.client.HTTPClient = acoustidServer.Client()
	chroma.client.Limiter = rate.NewLimiter(rate.Inf, 1)
	_ = mbServer
	return chroma
}

func mbClientFor(server *httptest.Server) *musicbrainz.MBClient {
	return &musicbrainz.MBClient{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
		Limiter:    rate.NewLimiter(rate.Inf, 1),
	}
}

func lookupResponse(id string, score float64, recordings ...acoustid.Recording) acoustid.LookupResponse {
	return acoustid.LookupResponse{
		Status: "ok",
		Results: []acoustid.LookupResult{{
			ID:         id,
			Score:      score,
			Recordings: recordings,
		}},
	}
}

func testMBRelease(id string, recordingIDs ...string) musicbrainz.Release {
	media := musicbrainz.Media{
		Position:   1,
		TrackCount: len(recordingIDs),
		Format:     "Digital Media",
	}
	for i, recordingID := range recordingIDs {
		track := musicbrainz.Track{
			ID:       fmt.Sprintf("%s-track-%d", id, i+1),
			Position: i + 1,
			Title:    fmt.Sprintf("Track %d", i+1),
		}
		track.Recording.ID = recordingID
		media.Tracks = append(media.Tracks, track)
	}
	return musicbrainz.Release{
		ID:    id,
		Title: "Release " + id,
		Media: []musicbrainz.Media{media},
	}
}

func startAcoustIDServer(t *testing.T, responses map[string]acoustid.LookupResponse) (*httptest.Server, *atomic.Int64) {
	t.Helper()

	var lookups atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lookups.Add(1)
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fingerprint := r.Form.Get("fingerprint")
		resp, ok := responses[fingerprint]
		if !ok {
			http.Error(w, "unexpected fingerprint "+fingerprint, http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server, &lookups
}

type requestRecorder struct {
	mu    sync.Mutex
	paths []string
}

func (r *requestRecorder) add(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append(r.paths, path)
}

func (r *requestRecorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.paths)
}

func startMBServer(t *testing.T, releases map[string]musicbrainz.Release) (*httptest.Server, *requestRecorder) {
	t.Helper()

	var requests requestRecorder
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.add(r.URL.Path)
		id := strings.TrimPrefix(r.URL.Path, "/release/")
		release, ok := releases[id]
		if !ok {
			http.Error(w, "unknown release "+id, http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(release); err != nil {
			t.Errorf("encode release: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func setupFakeFpcalc(t *testing.T, outputs map[string]chromaprint.Fingerprint) string {
	t.Helper()

	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "fpcalc.log")

	names := make([]string, 0, len(outputs))
	for name := range outputs {
		names = append(names, name)
	}
	sort.Strings(names)

	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	script.WriteString("printf '%s\\n' \"$1\" >> \"$FAKE_FPCALC_LOG\"\n")
	script.WriteString("base=${1##*/}\n")
	script.WriteString("case \"$base\" in\n")
	for _, name := range names {
		fp := outputs[name]
		fmt.Fprintf(&script, "  %s) printf 'DURATION=%d\\nFINGERPRINT=%s\\n';;\n", name, fp.Duration, fp.Fingerprint)
	}
	script.WriteString("  *) exit 1;;\nesac\n")

	binPath := filepath.Join(binDir, chromaprint.FpcalcCommand)
	require.NoError(t, os.WriteFile(binPath, []byte(script.String()), 0o755))
	t.Setenv("FAKE_FPCALC_LOG", logPath)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func copyEmptyFLAC(t *testing.T, path string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "cmd", "wrtag", "testdata", "empty.flac"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o644))
}

func readLines(t *testing.T, path string) []string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Fields(string(data))
}
