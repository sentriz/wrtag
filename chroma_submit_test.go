package wrtag

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/chromaprint"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

func TestShouldSubmitChromaMatch(t *testing.T) {
	t.Parallel()

	match := chromaMatch{fingerprint: "FP1", duration: 100, lookupComplete: true}
	assert.True(t, shouldSubmitChromaMatch(match))

	assert.False(t, shouldSubmitChromaMatch(chromaMatch{fingerprint: "FP1"}))
	assert.False(t, shouldSubmitChromaMatch(chromaMatch{lookupComplete: true}))
	assert.False(t, shouldSubmitChromaMatch(chromaMatch{fingerprint: "FP1", lookupComplete: true, acoustidID: "ac-1"}))

	assert.False(t, shouldSubmitChromaMatch(match, map[string][]string{
		normtag.AcoustIDID: {"ac-1"},
	}))
	assert.False(t, shouldSubmitChromaMatch(match, map[string][]string{
		normtag.AcoustIDFingerprint: {"FP1"},
	}))
	assert.True(t, shouldSubmitChromaMatch(match, map[string][]string{
		normtag.AcoustIDFingerprint: {"FP-OLD"},
	}, nil))
}

func TestSubmissionFromTags(t *testing.T) {
	t.Parallel()

	got := submissionFromTags("track.FLAC", map[string][]string{
		normtag.MusicBrainzRecordingID: {"rec-1"},
		normtag.Title:                  {"Title 1"},
		normtag.Artist:                 {"Artist 1"},
		normtag.Album:                  {"Album 1"},
		normtag.AlbumArtist:            {"Album Artist"},
		normtag.Date:                   {"2019-05-17"},
		normtag.TrackNumber:            {"1/2"},
		normtag.DiscNumber:             {"2/2"},
	}, "FP1", 100, tags.Properties{BitRate: 320})

	assert.Equal(t, acoustid.Submission{
		Fingerprint: "FP1",
		Duration:    100,
		MBID:        "rec-1",
		Track:       "Title 1",
		Artist:      "Artist 1",
		Album:       "Album 1",
		AlbumArtist: "Album Artist",
		Year:        2019,
		TrackNo:     1,
		DiscNo:      2,
		Bitrate:     320,
		FileFormat:  "FLAC",
	}, got)

	command := submissionForCommand("track.FLAC", map[string][]string{
		normtag.MusicBrainzRecordingID: {"rec-1"},
		normtag.Title:                  {"Ignored Title"},
	}, "FP1", 100, tags.Properties{BitRate: 320})
	assert.Equal(t, acoustid.Submission{
		Fingerprint: "FP1",
		Duration:    100,
		MBID:        "rec-1",
	}, command)
}

//nolint:paralleltest // mutates PATH via t.Setenv
func TestSubmitPathsChunksAndMetadata(t *testing.T) {
	const numTracks = submitBatchSize + 1

	outputs := make(map[string]chromaprint.Fingerprint, numTracks)
	names := make([]string, 0, numTracks)
	for i := range numTracks {
		name := fmt.Sprintf("track-%02d.flac", i)
		names = append(names, name)
		outputs[name] = chromaprint.Fingerprint{
			Duration:    100 + i,
			Fingerprint: fmt.Sprintf("FP%d", i),
		}
	}
	setupFakeFpcalcForSubmit(t, outputs)

	dir := t.TempDir()
	for _, name := range names {
		copyEmptyFLACForSubmit(t, filepath.Join(dir, name))
	}

	// First track has an MBID and should only submit that; second has textual metadata.
	mbtrack := filepath.Join(dir, names[0])
	require.NoError(t, tags.WriteTags(mbtrack, map[string][]string{
		normtag.MusicBrainzRecordingID: {"rec-0"},
		normtag.Title:                  {"Ignored Title"},
	}, 0))
	require.NoError(t, tags.WriteTags(mbtrack, map[string][]string{
		normtag.AcoustIDFingerprint: {"FP0"},
	}, 0))

	textTrack := filepath.Join(dir, names[1])
	require.NoError(t, tags.WriteTags(textTrack, map[string][]string{
		normtag.Title:       {"Title 1"},
		normtag.Artist:      {"Artist 1"},
		normtag.Album:       {"Album 1"},
		normtag.AlbumArtist: {"Album Artist"},
		normtag.Date:        {"2019-05-17"},
		normtag.TrackNumber: {"1/2"},
		normtag.DiscNumber:  {"2/2"},
	}, 0))

	var mu sync.Mutex
	var forms []url.Values
	var keys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/submit", r.URL.Path)
		if !assert.NoError(t, r.ParseForm()) {
			http.Error(w, "parse form", http.StatusBadRequest)
			return
		}
		mu.Lock()
		forms = append(forms, r.Form)
		keys = append(keys, r.Header.Get("Acoustid-App-Key")+"/"+r.Header.Get("Acoustid-User-Key"))
		mu.Unlock()
		if err := json.NewEncoder(w).Encode(acoustid.SubmitResponse{Status: "ok"}); err != nil {
			t.Errorf("encode submit response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client := &acoustid.Client{
		BaseURL:    server.URL,
		APIKey:     "app-key",
		UserAPIKey: "user-key",
		HTTPClient: server.Client(),
		Limiter:    rate.NewLimiter(rate.Inf, 1),
	}
	require.NoError(t, SubmitPaths(t.Context(), client, []string{dir}))

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, forms, 2)
	assert.Equal(t, []string{"app-key/user-key", "app-key/user-key"}, keys)

	first := forms[0]
	assert.Equal(t, "100", first.Get("duration.0"))
	assert.Equal(t, "FP0", first.Get("fingerprint.0"))
	assert.Equal(t, "rec-0", first.Get("mbid.0"))
	assert.Empty(t, first.Get("track.0"))
	assert.Empty(t, first.Get("artist.0"))
	assert.Equal(t, "101", first.Get("duration.1"))
	assert.Equal(t, "FP1", first.Get("fingerprint.1"))
	assert.Empty(t, first.Get("mbid.1"))
	assert.Equal(t, "Title 1", first.Get("track.1"))
	assert.Equal(t, "Artist 1", first.Get("artist.1"))
	assert.Equal(t, "Album 1", first.Get("album.1"))
	assert.Equal(t, "Album Artist", first.Get("albumartist.1"))
	assert.Equal(t, "2019", first.Get("year.1"))
	assert.Equal(t, "1", first.Get("trackno.1"))
	assert.Equal(t, "2", first.Get("discno.1"))
	assert.Equal(t, "FLAC", first.Get("fileformat.1"))
	assert.Equal(t, "FP63", first.Get("fingerprint.63"))
	assert.Empty(t, first.Get("fingerprint.64"))
	assert.Empty(t, first.Get("fingerprint"))

	second := forms[1]
	assert.Equal(t, strconv.Itoa(100+64), second.Get("duration"))
	assert.Equal(t, "FP64", second.Get("fingerprint"))
	assert.Empty(t, second.Get("duration.0"))
}

func TestSubmitPathsRequiresKeys(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, SubmitPaths(t.Context(), nil, nil), acoustid.ErrMissingAPIKey)
	require.ErrorIs(t, SubmitPaths(t.Context(), &acoustid.Client{}, nil), acoustid.ErrMissingAPIKey)
	require.ErrorIs(t, SubmitPaths(t.Context(), &acoustid.Client{APIKey: "app"}, nil), acoustid.ErrMissingUserKey)
}

func TestSubmitPathsSkipsKnownAcoustID(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		http.Error(w, "should not submit a known acoustid", http.StatusTeapot)
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	track := filepath.Join(dir, "known.flac")
	copyEmptyFLACForSubmit(t, track)
	require.NoError(t, tags.WriteTags(track, map[string][]string{
		normtag.AcoustIDID:             {"known-acoustid"},
		normtag.MusicBrainzRecordingID: {"rec-known"},
	}, tags.Clear))

	client := &acoustid.Client{
		BaseURL:    server.URL,
		APIKey:     "app-key",
		UserAPIKey: "user-key",
		HTTPClient: server.Client(),
	}
	require.NoError(t, SubmitPaths(t.Context(), client, []string{dir}))
	mu.Lock()
	defer mu.Unlock()
	assert.Zero(t, calls)
}

func TestWalkAudioFilesSymlinkRoot(t *testing.T) {
	t.Parallel()

	realDir := t.TempDir()
	track := filepath.Join(realDir, "track.flac")
	copyEmptyFLACForSubmit(t, track)

	linkDir := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(realDir, linkDir))

	var paths []string
	require.NoError(t, walkAudioFiles([]string{linkDir}, func(path string) error {
		paths = append(paths, path)
		return nil
	}))
	require.Len(t, paths, 1)
	assert.Equal(t, "track.flac", filepath.Base(paths[0]))
}

func TestSubmitPathsSkipsEmptyFingerprint(t *testing.T) {
	binDir := t.TempDir()
	fpcalc := filepath.Join(binDir, chromaprint.FpcalcCommand)
	require.NoError(t, os.WriteFile(fpcalc, []byte("#!/bin/sh\necho 'ERROR: Empty fingerprint' >&2\nexit 2\n"), 0o755))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir := t.TempDir()
	copyEmptyFLACForSubmit(t, filepath.Join(dir, "short.flac"))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "should not submit an empty fingerprint", http.StatusTeapot)
	}))
	t.Cleanup(server.Close)
	client := &acoustid.Client{
		BaseURL:    server.URL,
		APIKey:     "app-key",
		UserAPIKey: "user-key",
		HTTPClient: server.Client(),
	}
	require.NoError(t, SubmitPaths(t.Context(), client, []string{dir}))
}

//nolint:paralleltest // mutates PATH via t.Setenv
func TestMatchChromaTracksRetriesFailedLookup(t *testing.T) {
	setupFakeFpcalcForSubmit(t, map[string]chromaprint.Fingerprint{
		"track1.flac": {Duration: 100, Fingerprint: "FP1"},
	})

	var mu sync.Mutex
	var lookups int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/lookup", r.URL.Path)
		mu.Lock()
		lookups++
		attempt := lookups
		mu.Unlock()
		if attempt == 1 {
			http.Error(w, "temporary failure", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","results":[]}`))
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Chroma: true,
		AcoustIDClient: acoustid.Client{
			BaseURL:    server.URL,
			APIKey:     "app-key",
			UserAPIKey: "user-key",
			HTTPClient: server.Client(),
			Limiter:    rate.NewLimiter(rate.Inf, 1),
		},
	}
	pathTags := []PathTags{{Path: "/music/track1.flac", Tags: map[string][]string{}}}

	first := matchChromaTracks(t.Context(), cfg, pathTags)
	require.Len(t, first, 1)
	assert.False(t, first[0].lookupComplete)
	dest := map[string][]string{}
	applyChromaTags(dest, first[0])
	assert.Empty(t, normtag.Get(dest, normtag.AcoustIDFingerprint))
	assert.False(t, shouldSubmitChromaMatch(first[0], dest))

	second := matchChromaTracks(t.Context(), cfg, pathTags)
	require.Len(t, second, 1)
	assert.True(t, second[0].lookupComplete)
	priorTags := dest // first import left no fingerprint tag
	dest = map[string][]string{}
	applyChromaTags(dest, second[0])
	assert.Equal(t, "FP1", normtag.Get(dest, normtag.AcoustIDFingerprint))
	// The retried import submits the previously untagged track. Once the
	// fingerprint is written, a later import skips resubmission.
	assert.True(t, shouldSubmitChromaMatch(second[0], priorTags))
	assert.False(t, shouldSubmitChromaMatch(second[0], dest))
}

func setupFakeFpcalcForSubmit(t *testing.T, outputs map[string]chromaprint.Fingerprint) {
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
}

func copyEmptyFLACForSubmit(t *testing.T, path string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("cmd", "wrtag", "testdata", "empty.flac"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o644))
}
