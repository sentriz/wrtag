package wrtag

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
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
		require.NoError(t, r.ParseForm())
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
	require.NoError(t, SubmitPaths(context.Background(), client, []string{dir}))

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
	assert.Equal(t, fmt.Sprintf("%d", 100+64), second.Get("duration"))
	assert.Equal(t, "FP64", second.Get("fingerprint"))
	assert.Empty(t, second.Get("duration.0"))
}

func TestSubmitPathsRequiresKeys(t *testing.T) {
	require.ErrorIs(t, SubmitPaths(context.Background(), nil, nil), acoustid.ErrMissingAPIKey)
	require.ErrorIs(t, SubmitPaths(context.Background(), &acoustid.Client{}, nil), acoustid.ErrMissingAPIKey)
	require.ErrorIs(t, SubmitPaths(context.Background(), &acoustid.Client{APIKey: "app"}, nil), acoustid.ErrMissingUserKey)
}

func setupFakeFpcalcForSubmit(t *testing.T, outputs map[string]chromaprint.Fingerprint) string {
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

func copyEmptyFLACForSubmit(t *testing.T, path string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("cmd", "wrtag", "testdata", "empty.flac"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o644))
}
