package checks_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

type fakeReleaseGetter struct {
	mu       sync.Mutex
	releases map[string]*musicbrainz.Release
	err      error
	calls    map[string]int
}

func (f *fakeReleaseGetter) GetRelease(_ context.Context, mbid string) (*musicbrainz.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[mbid]++
	if f.err != nil {
		return nil, f.err
	}
	release, ok := f.releases[mbid]
	if !ok {
		return nil, errors.New("release not found")
	}
	return release, nil
}

func (f *fakeReleaseGetter) callCount(mbid string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[mbid]
}

func makeRelease(id, title string, trackTitles ...string) *musicbrainz.Release {
	release := &musicbrainz.Release{
		ID:    id,
		Title: title,
		Artists: []musicbrainz.ArtistCredit{{
			Name:   "Artist",
			Artist: musicbrainz.Artist{Name: "Artist"},
		}},
		Media: []musicbrainz.Media{{
			Format:     "CD",
			Position:   1,
			TrackCount: len(trackTitles),
		}},
	}
	for i, trackTitle := range trackTitles {
		var track musicbrainz.Track
		track.ID = id + "-track-" + string(rune('1'+i))
		track.Position = i + 1
		track.Title = trackTitle
		track.Recording.ID = id + "-recording-" + string(rune('1'+i))
		release.Media[0].Tracks = append(release.Media[0].Tracks, track)
	}
	return release
}

func parsePathFormat(t *testing.T, str string) *pathformat.Format {
	t.Helper()
	var pf pathformat.Format
	require.NoError(t, pf.Parse(str))
	return &pf
}

func TestPathCheck(t *testing.T) {
	t.Parallel()

	const mbid = "11111111-1111-1111-1111-111111111111"
	root := t.TempDir()
	releases := &fakeReleaseGetter{releases: map[string]*musicbrainz.Release{
		mbid: makeRelease(mbid, "Album", "One", "Two"),
	}}
	pf := parsePathFormat(t, filepath.Join(root, "albums", "{{ .Release.ID }}", "{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}"))

	check := checks.NewPathCheck(pf, releases, false)
	assert.Equal(t, "path", check.Name())

	trackTags := func(number string) map[string][]string {
		return map[string][]string{
			normtag.MusicBrainzReleaseID: {mbid},
			normtag.TrackNumber:          {number},
		}
	}

	t.Run("match", func(t *testing.T) {
		t.Parallel()
		expected1 := filepath.Join(root, "albums", mbid, "01 One.flac")
		expected2 := filepath.Join(root, "albums", mbid, "02 Two.flac")
		findings, err := check.Check(context.Background(), checks.Subject{
			Root: filepath.Join(root, "albums"),
			Dir:  filepath.Dir(expected1),
			Tracks: []checks.Track{
				{Path: expected1, Tags: trackTags("1")},
				{Path: expected2, Tags: trackTags("2")},
			},
		})
		require.NoError(t, err)
		assert.Empty(t, findings)
	})

	t.Run("mismatch", func(t *testing.T) {
		t.Parallel()
		check := checks.NewPathCheck(pf, releases, false)
		actual1 := filepath.Join(root, "albums", mbid, "01 Wrong.flac")
		expected1 := filepath.Join(root, "albums", mbid, "01 One.flac")
		findings, err := check.Check(context.Background(), checks.Subject{
			Root: filepath.Join(root, "albums"),
			Dir:  filepath.Dir(actual1),
			Tracks: []checks.Track{
				{Path: actual1, Tags: trackTags("1")},
				{Path: filepath.Join(root, "albums", mbid, "02 Two.flac"), Tags: trackTags("2")},
			},
		})
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Equal(t, checks.Finding{
			Check:    "path",
			Severity: checks.SeverityError,
			Path:     actual1,
			Message:  `expected path "` + expected1 + `"`,
			Data:     map[string]any{"expected": expected1, "actual": actual1},
		}, findings[0])
	})

	t.Run("offline", func(t *testing.T) {
		t.Parallel()
		releases := &fakeReleaseGetter{}
		check := checks.NewPathCheck(pf, releases, true)
		findings, err := check.Check(context.Background(), checks.Subject{
			Dir:    filepath.Join(root, "albums", "wrong"),
			Tracks: []checks.Track{{Path: filepath.Join(root, "albums", "wrong", "01 One.flac"), Tags: trackTags("1")}},
		})
		require.NoError(t, err)
		assert.Empty(t, findings)
		assert.Zero(t, releases.callCount(mbid))
	})

	t.Run("network error cached", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("network down")
		releases := &fakeReleaseGetter{err: boom}
		check := checks.NewPathCheck(pf, releases, false)
		subject := checks.Subject{
			Dir:    filepath.Join(root, "albums", "wrong"),
			Tracks: []checks.Track{{Path: filepath.Join(root, "albums", "wrong", "01 One.flac"), Tags: trackTags("1")}},
		}

		for range 2 {
			findings, err := check.Check(context.Background(), subject)
			require.NoError(t, err)
			require.Len(t, findings, 1)
			assert.Equal(t, checks.SeverityError, findings[0].Severity)
			assert.Equal(t, subject.Dir, findings[0].Path)
			assert.Contains(t, findings[0].Message, "fetch release "+mbid)
			assert.Contains(t, findings[0].Message, "network down")
		}
		assert.Equal(t, 1, releases.callCount(mbid))
	})

	t.Run("missing mbid", func(t *testing.T) {
		t.Parallel()
		releases := &fakeReleaseGetter{}
		check := checks.NewPathCheck(pf, releases, false)
		findings, err := check.Check(context.Background(), checks.Subject{
			Dir:    filepath.Join(root, "albums", "wrong"),
			Tracks: []checks.Track{{Path: filepath.Join(root, "albums", "wrong", "01 One.flac"), Tags: map[string][]string{}}},
		})
		require.NoError(t, err)
		assert.Empty(t, findings)
		assert.Zero(t, releases.callCount(mbid))
	})

	t.Run("track count mismatch", func(t *testing.T) {
		t.Parallel()
		check := checks.NewPathCheck(pf, releases, false)
		findings, err := check.Check(context.Background(), checks.Subject{
			Dir:    filepath.Join(root, "albums", "wrong"),
			Tracks: []checks.Track{{Path: filepath.Join(root, "albums", "wrong", "01 One.flac"), Tags: trackTags("1")}},
		})
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Equal(t, checks.SeverityWarning, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "track count mismatch")
	})
}

func TestFixtureLibraryAllFindings(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	root := filepath.Join(tmp, "albums")
	releaseDir := filepath.Join(root, "release")
	require.NoError(t, os.MkdirAll(releaseDir, 0o755))

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	trackPath := filepath.Join(releaseDir, "track.flac")
	require.NoError(t, os.WriteFile(trackPath, flac, 0o644))

	const mbid = "22222222-2222-2222-2222-222222222222"
	trackTags := map[string][]string{
		normtag.MusicBrainzReleaseID: {mbid},
		normtag.TrackNumber:          {"1"},
		"CUSTOM_TAG":                 {"x"},
	}
	require.NoError(t, tags.WriteTags(trackPath, trackTags, tags.Clear))
	orphanPath := filepath.Join(releaseDir, "stray.txt")
	require.NoError(t, os.WriteFile(orphanPath, []byte("stray"), 0o644))

	before, err := os.ReadFile(trackPath)
	require.NoError(t, err)

	pf := parsePathFormat(t, filepath.Join(root, "{{ .Release.ID }}", "{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}"))
	releases := &fakeReleaseGetter{releases: map[string]*musicbrainz.Release{
		mbid: makeRelease(mbid, "Album", "Title"),
	}}

	registry := checks.NewRegistry()
	require.NoError(t, registry.Register(checks.NewTagsCheck(nil, nil)))
	require.NoError(t, registry.Register(checks.NewOrphanCheck(map[string]struct{}{"*.log": {}})))
	require.NoError(t, registry.Register(checks.NewPathCheck(pf, releases, false)))
	selected, err := registry.Select(nil)
	require.NoError(t, err)

	findings, err := checks.Run(context.Background(), selected, root, nil)
	require.NoError(t, err)

	var got []string
	for _, f := range findings {
		got = append(got, f.Check+"|"+string(f.Severity)+"|"+filepath.Base(f.Path)+"|"+f.Message)
	}
	expectedPath := filepath.Join(root, mbid, "01 Title.flac")
	assert.Equal(t, []string{
		"orphan|warning|stray.txt|orphan file",
		"path|error|track.flac|expected path \"" + expectedPath + "\"",
		"tags|warning|track.flac|unrecognised tag CUSTOM_TAG",
		"tags|error|track.flac|missing required tag ARTIST",
		"tags|error|track.flac|missing required tag MUSICBRAINZ_TRACKID",
		"tags|error|track.flac|missing required tag TITLE",
	}, got)

	after, err := os.ReadFile(trackPath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "lint checks must not mutate files")

	// offline run skips the network-dependent path check
	registryOffline := checks.NewRegistry()
	require.NoError(t, registryOffline.Register(checks.NewTagsCheck(nil, nil)))
	require.NoError(t, registryOffline.Register(checks.NewOrphanCheck(nil)))
	require.NoError(t, registryOffline.Register(checks.NewPathCheck(pf, &fakeReleaseGetter{}, true)))
	selected, err = registryOffline.Select(nil)
	require.NoError(t, err)
	findings, err = checks.Run(context.Background(), selected, root, nil)
	require.NoError(t, err)
	for _, f := range findings {
		assert.NotEqual(t, "path", f.Check)
	}
}
