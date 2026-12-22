package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/researchlink"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
	"golang.org/x/time/rate"
)

type fakeBatchAddon struct {
	processed atomic.Int32
	flushes   atomic.Int32
	flushErr  error
}

func (a *fakeBatchAddon) Check() error { return nil }

func (a *fakeBatchAddon) ProcessRelease(context.Context, string, []string) error {
	a.processed.Add(1)
	return nil
}

func (a *fakeBatchAddon) Flush(context.Context) error {
	a.flushes.Add(1)
	return a.flushErr
}

func TestRunSyncFlushesAddonsOncePerBatch(t *testing.T) {
	t.Parallel()

	srv := newFakeMusicBrainzServer(t)
	defer srv.Close()

	root := t.TempDir()
	cfg := newTestConfig(t, root, srv.URL)
	addn := &fakeBatchAddon{}
	cfg.Addons = append(cfg.Addons, addn)

	dirs := []string{
		newTestReleaseDir(t, "11111111-1111-1111-1111-111111111111"),
		newTestReleaseDir(t, "22222222-2222-2222-2222-222222222222"),
	}

	var stats syncStats
	require.NoError(t, runSync(t.Context(), cfg, &stats, dirs, 0, 0, false, 2))

	assert.Equal(t, int32(2), addn.processed.Load())
	assert.Equal(t, int32(1), addn.flushes.Load())
}

func TestRunOperationFlushesAddons(t *testing.T) {
	t.Parallel()

	srv := newFakeMusicBrainzServer(t)
	defer srv.Close()

	root := t.TempDir()
	cfg := newTestConfig(t, root, srv.URL)
	addn := &fakeBatchAddon{}
	cfg.Addons = append(cfg.Addons, addn)

	srcDir := newTestReleaseDir(t, "11111111-1111-1111-1111-111111111111")
	var rl researchlink.Builder
	require.NoError(t, runOperation(t.Context(), cfg, &rl, wrtag.NewCopy(false), srcDir, wrtag.Always, ""))

	assert.Equal(t, int32(1), addn.processed.Load())
	assert.Equal(t, int32(1), addn.flushes.Load())
}

func newTestConfig(t *testing.T, root, mbURL string) *wrtag.Config {
	t.Helper()

	cfg := &wrtag.Config{
		MusicBrainzClient: musicbrainz.MBClient{
			BaseURL:    mbURL + "/ws/2/",
			HTTPClient: srvHTTPClient,
			Limiter:    rate.NewLimiter(rate.Inf, 0),
		},
		CoverUpgrade: wrtag.CoverUpgradeNever,
		FileMode:     0o644,
		KeepFiles:    map[string]struct{}{},
	}
	require.NoError(t, cfg.PathFormat.Parse(filepath.Join(root, "music", "{{ .Release.Title | safepath }}", "{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}")))
	return cfg
}

var srvHTTPClient = &http.Client{}

func newFakeMusicBrainzServer(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := filepath.Base(r.URL.Path)
		if !strings.HasPrefix(r.URL.Path, "/ws/2/release/") {
			http.NotFound(w, r)
			return
		}
		resp := map[string]any{
			"id":    id,
			"title": "Release " + id[:4],
			"artist-credit": []map[string]any{
				{"name": "Artist", "joinphrase": "", "artist": map[string]any{"id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "name": "Artist"}},
			},
			"release-group": map[string]any{
				"id":    "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
				"title": "Release " + id[:4],
			},
			"media": []map[string]any{
				{
					"position":    1,
					"track-count": 1,
					"format":      "Digital Media",
					"tracks": []map[string]any{
						{
							"id":       "cccccccc-cccc-cccc-cccc-cccccccccccc",
							"position": 1,
							"title":    "Track",
							"recording": map[string]any{
								"id":    "dddddddd-dddd-dddd-dddd-dddddddddddd",
								"title": "Track",
							},
						},
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

func newTestReleaseDir(t *testing.T, mbID string) string {
	t.Helper()

	dir := t.TempDir()
	data, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)

	path := filepath.Join(dir, "track.flac")
	require.NoError(t, os.WriteFile(path, data, 0o644))

	tg := map[string][]string{}
	normtag.Set(tg, normtag.MusicBrainzReleaseID, mbID)
	normtag.Set(tg, normtag.Title, "Track")
	normtag.Set(tg, normtag.Artist, "Artist")
	normtag.Set(tg, normtag.Album, "Release "+mbID[:4])
	normtag.Set(tg, normtag.TrackNumber, "1")
	require.NoError(t, tags.WriteTags(path, tg, tags.Clear))

	return dir
}

var _ addon.Addon = (*fakeBatchAddon)(nil)
var _ addon.Flusher = (*fakeBatchAddon)(nil)

func (a *fakeBatchAddon) String() string { return fmt.Sprintf("fake (%d)", a.processed.Load()) }
