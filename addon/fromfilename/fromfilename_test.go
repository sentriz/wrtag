package fromfilename

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/tags/normtag"
)

type wantTrack struct {
	title, artist, track string
}

func makeRelease(fileNames ...string) *addon.Release {
	release := &addon.Release{Dir: "/music"}
	for _, name := range fileNames {
		release.Tracks = append(release.Tracks, addon.Track{
			SourcePath: "/music/" + name,
			Tags:       map[string][]string{},
		})
	}
	return release
}

func assertTracks(t *testing.T, release *addon.Release, want []wantTrack) {
	t.Helper()

	require.Len(t, release.Tracks, len(want))
	for i, w := range want {
		tags := release.Tracks[i].Tags
		assert.Equal(t, w.title, normtag.Get(tags, normtag.Title), "track %d title", i)
		assert.Equal(t, w.artist, normtag.Get(tags, normtag.Artist), "track %d artist", i)
		assert.Equal(t, w.track, normtag.Get(tags, normtag.TrackNumber), "track %d track number", i)
	}
}

func TestEnrichReleasePatterns(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		files []string
		want  []wantTrack
	}{
		{
			name: "track artist title",
			files: []string{
				"01 - The Artist - Song One.flac",
				"02. - The Artist - Song Two.m4a",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist", track: "1"},
				{title: "Song Two", artist: "The Artist", track: "2"},
			},
		},
		{
			name: "track artist title compact",
			files: []string{
				"01-The_Artist-Song_One.m4a",
				"02.-The_Artist-Song_Two.m4a",
			},
			want: []wantTrack{
				{title: "Song_One", artist: "The_Artist", track: "1"},
				{title: "Song_Two", artist: "The_Artist", track: "2"},
			},
		},
		{
			name: "artist title",
			files: []string{
				"The Artist - Song One.flac",
				"The Artist - Song Two.flac",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist"},
				{title: "Song Two", artist: "The Artist"},
			},
		},
		{
			name: "swapped artist and title",
			files: []string{
				"Song One - The Artist.flac",
				"Song Two - The Artist.flac",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist"},
				{title: "Song Two", artist: "The Artist"},
			},
		},
		{
			name: "track title",
			files: []string{
				"01 - Song One.flac",
				"02. - Song Two.flac",
			},
			want: []wantTrack{
				{title: "Song One", track: "1"},
				{title: "Song Two", track: "2"},
			},
		},
		{
			name: "title by artist",
			files: []string{
				"Song One by The Artist.flac",
				"Song Two by The Artist.flac",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist"},
				{title: "Song Two", artist: "The Artist"},
			},
		},
		{
			name: "track prefix",
			files: []string{
				"track01.flac",
				"track 2.flac",
			},
			want: []wantTrack{
				{title: "track01", track: "1"},
				{title: "track 2", track: "2"},
			},
		},
		{
			name: "bare track numbers",
			files: []string{
				"01.flac",
				"02.flac",
			},
			want: []wantTrack{
				{title: "01", track: "1"},
				{title: "02", track: "2"},
			},
		},
		{
			name: "title only",
			files: []string{
				"Song One.flac",
				"Song Two.flac",
			},
			want: []wantTrack{
				{title: "Song One"},
				{title: "Song Two"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := makeRelease(tc.files...)
			err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
			require.NoError(t, err)
			assertTracks(t, release, tc.want)
		})
	}
}

func TestEnrichReleaseTrailingTagIgnored(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"01 - The Artist - Song One - live.flac",
		"02 - The Artist - Song Two - studio.flac",
	)
	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assertTracks(t, release, []wantTrack{
		{title: "Song One", artist: "The Artist", track: "1"},
		{title: "Song Two", artist: "The Artist", track: "2"},
	})
}

func TestEnrichReleaseAbortsMixedPatterns(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"01 - The Artist - Song One.flac",
		"Song Two by The Artist.flac",
	)
	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assertTracks(t, release, []wantTrack{
		{},
		{},
	})
}

func TestEnrichReleaseAbortsWhenArtistAndTitleVary(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"Song One - Artist A.flac",
		"Song Two - Artist B.flac",
	)
	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assertTracks(t, release, []wantTrack{
		{},
		{},
	})
}

func TestEnrichReleaseOnlyFillsMissingTags(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(release.Tracks[0].Tags, normtag.Title, "Existing Title")
	normtag.Set(release.Tracks[0].Tags, normtag.Artist, "Existing Artist")
	normtag.Set(release.Tracks[0].Tags, normtag.TrackNumber, "7")
	normtag.Set(release.Tracks[1].Tags, normtag.Artist, "Existing Artist")

	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assertTracks(t, release, []wantTrack{
		{title: "Existing Title", artist: "Existing Artist", track: "7"},
		{title: "Song Two", artist: "Existing Artist", track: "2"},
	})
}

func TestEnrichReleaseSkipsWhenNoMissingTitles(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(release.Tracks[0].Tags, normtag.Title, "Song One")
	normtag.Set(release.Tracks[1].Tags, normtag.Title, "Song Two")

	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assert.Empty(t, normtag.Get(release.Tracks[0].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(release.Tracks[0].Tags, normtag.TrackNumber))
	assert.Empty(t, normtag.Get(release.Tracks[1].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(release.Tracks[1].Tags, normtag.TrackNumber))
}

func TestEnrichReleaseMultiDisc(t *testing.T) {
	t.Parallel()

	release := makeRelease(
		"disc 1/01 - The Artist - Disc One Song.flac",
		"disc 2/01 - The Artist - Disc Two Song.flac",
	)
	normtag.Set(release.Tracks[0].Tags, normtag.DiscNumber, "1")
	normtag.Set(release.Tracks[1].Tags, normtag.DiscNumber, "2")

	err := FromFilenameAddon{}.EnrichRelease(context.Background(), release)
	require.NoError(t, err)
	assertTracks(t, release, []wantTrack{
		{title: "Disc One Song", artist: "The Artist", track: "1"},
		{title: "Disc Two Song", artist: "The Artist", track: "1"},
	})
	assert.Equal(t, "1", normtag.Get(release.Tracks[0].Tags, normtag.DiscNumber))
	assert.Equal(t, "2", normtag.Get(release.Tracks[1].Tags, normtag.DiscNumber))
}

func TestNewFromFilenameAddonRejectsOptions(t *testing.T) {
	t.Parallel()

	_, err := NewFromFilenameAddon("force")
	require.Error(t, err)
}
