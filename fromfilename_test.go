package wrtag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/tags/normtag"
)

type wantTrack struct {
	title, artist, track string
}

func makeRelease(fileNames ...string) []PathTags {
	pathTags := make([]PathTags, 0, len(fileNames))
	for _, name := range fileNames {
		pathTags = append(pathTags, PathTags{
			Path: "/music/" + name,
			Tags: map[string][]string{},
		})
	}
	return pathTags
}

func assertTracks(t *testing.T, pathTags []PathTags, want []wantTrack) {
	t.Helper()

	require.Len(t, pathTags, len(want))
	for i, w := range want {
		tags := pathTags[i].Tags
		assert.Equal(t, w.title, normtag.Get(tags, normtag.Title), "track %d title", i)
		assert.Equal(t, w.artist, normtag.Get(tags, normtag.Artist), "track %d artist", i)
		assert.Equal(t, w.track, normtag.Get(tags, normtag.TrackNumber), "track %d track number", i)
	}
}

func TestEnrichFromFilenamePatterns(t *testing.T) {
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
			name: "track artist title",
			files: []string{
				"01 The Artist - Song One.flac",
				"02. The Artist - Song Two.flac",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist", track: "1"},
				{title: "Song Two", artist: "The Artist", track: "2"},
			},
		},
		{
			name: "track total title",
			files: []string{
				"01.21 Buddha Muzik.flac",
				"02.21 Electric Funk.flac",
			},
			want: []wantTrack{
				{title: "Buddha Muzik", track: "1"},
				{title: "Electric Funk", track: "2"},
			},
		},
		{
			name: "track total artist title",
			files: []string{
				"01.21 The Artist - Song One.flac",
				"02.21 The Artist - Song Two.flac",
			},
			want: []wantTrack{
				{title: "Song One", artist: "The Artist", track: "1"},
				{title: "Song Two", artist: "The Artist", track: "2"},
			},
		},
		{
			name: "track total title with dash",
			files: []string{
				"01.07 Apocalypse des animaux - generique.flac",
				"02.07 La petite fille de la mer.flac",
			},
			want: []wantTrack{
				{title: "Apocalypse des animaux - generique", track: "1"},
				{title: "La petite fille de la mer", track: "2"},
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
			name: "single numbered track",
			files: []string{
				"01 - Song One.flac",
			},
			want: []wantTrack{
				{title: "Song One", track: "1"},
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

			pathTags := makeRelease(tc.files...)
			enrichFromFilename(pathTags)
			assertTracks(t, pathTags, tc.want)
		})
	}
}

func TestFilenameTrackNumbers(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"04.07 Apocalypse des animaux - generique.flac",
		"05.07 La petite fille de la mer.flac",
	)
	tracks, ok := filenameTrackNumbers(pathTags)
	require.True(t, ok)
	assert.Equal(t, "4", tracks[pathTags[0].Path])
	assert.Equal(t, "5", tracks[pathTags[1].Path])

	pathTags = makeRelease("Song One.flac", "Song Two.flac")
	_, ok = filenameTrackNumbers(pathTags)
	assert.False(t, ok)

	pathTags = makeRelease("01 - Duplicate.flac", "01 - Duplicate too.flac")
	_, ok = filenameTrackNumbers(pathTags)
	assert.False(t, ok)
}

func TestEnrichFromFilenameTrackArtistTitleTrailingTagIgnored(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01 The Artist - Song One - live.flac",
		"02 The Artist - Song Two - studio.flac",
	)
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "Song One", artist: "The Artist", track: "1"},
		{title: "Song Two", artist: "The Artist", track: "2"},
	})
}

// A single "A - B" filename has no evidence for whether it is artist-title or
// title-artist, so it is treated as artist-title. Swapped detection needs at
// least two files where one field is constant.
func TestEnrichFromFilenameSingleFileAmbiguous(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease("Song One - The Artist.flac")
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "The Artist", artist: "Song One"},
	})

	pathTags = makeRelease("The Artist - Song One.flac")
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "Song One", artist: "The Artist"},
	})
}

func TestEnrichFromFilenameTrailingTagIgnored(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01 - The Artist - Song One - live.flac",
		"02 - The Artist - Song Two - studio.flac",
	)
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "Song One", artist: "The Artist", track: "1"},
		{title: "Song Two", artist: "The Artist", track: "2"},
	})
}

func TestEnrichFromFilenameAbortsMixedPatterns(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01 - The Artist - Song One.flac",
		"Song Two by The Artist.flac",
	)
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{},
		{},
	})
}

func TestEnrichFromFilenameAbortsWhenArtistAndTitleVary(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"Song One - Artist A.flac",
		"Song Two - Artist B.flac",
	)
	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{},
		{},
	})
}

func TestEnrichFromFilenameOnlyFillsMissingTags(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(pathTags[0].Tags, normtag.Title, "Existing Title")
	normtag.Set(pathTags[0].Tags, normtag.Artist, "Existing Artist")
	normtag.Set(pathTags[0].Tags, normtag.TrackNumber, "7")
	normtag.Set(pathTags[1].Tags, normtag.Artist, "Existing Artist")

	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "Existing Title", artist: "Existing Artist", track: "7"},
		{title: "Song Two", artist: "Existing Artist", track: "2"},
	})
}

func TestEnrichFromFilenameSkipsWhenNoMissingTitles(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(pathTags[0].Tags, normtag.Title, "Song One")
	normtag.Set(pathTags[1].Tags, normtag.Title, "Song Two")

	enrichFromFilename(pathTags)
	assert.Empty(t, normtag.Get(pathTags[0].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(pathTags[0].Tags, normtag.TrackNumber))
	assert.Empty(t, normtag.Get(pathTags[1].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(pathTags[1].Tags, normtag.TrackNumber))
}

func TestReleaseSearchTagsFromPartiallyTaggedTracks(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease("01.21 Untagged.flac", "02.21 Tagged.flac")
	normtag.Set(pathTags[1].Tags, normtag.Album, "Album")
	normtag.Set(pathTags[1].Tags, normtag.Artist, "Artist")
	normtag.Set(pathTags[1].Tags, normtag.Date, "2013-05-01")

	got := releaseSearchTags(pathTags)
	assert.Equal(t, "Album", normtag.Get(got, normtag.Album))
	assert.Equal(t, "Artist", normtag.Get(got, normtag.Artist))
	assert.Equal(t, "2013-05-01", normtag.Get(got, normtag.Date))
}

func TestPropagateUniformReleaseTags(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"01.07 Apocalypse des animaux - generique.flac",
		"02.07 La petite fille de la mer.flac",
		"03.07 Le Singe bleu.flac",
	)
	normtag.Set(pathTags[1].Tags, normtag.Title, "La petite fille de la mer")
	normtag.Set(pathTags[1].Tags, normtag.TrackNumber, "2")
	normtag.Set(pathTags[1].Tags, normtag.Album, "Album")
	normtag.Set(pathTags[1].Tags, normtag.AlbumArtist, "Artist")
	normtag.Set(pathTags[1].Tags, normtag.Artist, "Artist")
	normtag.Set(pathTags[1].Tags, normtag.Date, "1973")

	enrichFromFilename(pathTags)
	propagateReleaseTags(pathTags)

	assertTracks(t, pathTags, []wantTrack{
		{title: "Apocalypse des animaux - generique", artist: "Artist", track: "1"},
		{title: "La petite fille de la mer", artist: "Artist", track: "2"},
		{title: "Le Singe bleu", artist: "Artist", track: "3"},
	})
	for _, pt := range pathTags {
		assert.Equal(t, "Album", normtag.Get(pt.Tags, normtag.Album))
		assert.Equal(t, "Artist", normtag.Get(pt.Tags, normtag.AlbumArtist))
		assert.Equal(t, "1973", normtag.Get(pt.Tags, normtag.Date))
	}
}

func TestEnrichFromFilenameMultiDisc(t *testing.T) {
	t.Parallel()

	pathTags := makeRelease(
		"disc 1/01 - The Artist - Disc One Song.flac",
		"disc 2/01 - The Artist - Disc Two Song.flac",
	)
	normtag.Set(pathTags[0].Tags, normtag.DiscNumber, "1")
	normtag.Set(pathTags[1].Tags, normtag.DiscNumber, "2")

	enrichFromFilename(pathTags)
	assertTracks(t, pathTags, []wantTrack{
		{title: "Disc One Song", artist: "The Artist", track: "1"},
		{title: "Disc Two Song", artist: "The Artist", track: "1"},
	})
	assert.Equal(t, "1", normtag.Get(pathTags[0].Tags, normtag.DiscNumber))
	assert.Equal(t, "2", normtag.Get(pathTags[1].Tags, normtag.DiscNumber))
}

func makePathRelease(srcDir string, fileNames ...string) []PathTags {
	pathTags := make([]PathTags, 0, len(fileNames))
	for _, name := range fileNames {
		pathTags = append(pathTags, PathTags{
			Path: srcDir + "/" + name,
			Tags: map[string][]string{},
		})
	}
	return pathTags
}

func assertPathTags(t *testing.T, pathTags []PathTags, wantAlbum, wantAlbumArtist, wantArtist, wantDate string) {
	t.Helper()
	for i, pt := range pathTags {
		assert.Equal(t, wantAlbum, normtag.Get(pt.Tags, normtag.Album), "track %d album", i)
		assert.Equal(t, wantAlbumArtist, normtag.Get(pt.Tags, normtag.AlbumArtist), "track %d album artist", i)
		assert.Equal(t, wantArtist, normtag.Get(pt.Tags, normtag.Artist), "track %d artist", i)
		assert.Equal(t, wantDate, normtag.Get(pt.Tags, normtag.Date), "track %d date", i)
	}
}

func TestEnrichFromPathStandardLayout(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Traxman/(2013) Teklife, Volume 3 The Architek"
	pathTags := makePathRelease(srcDir, "01.21 Buddha Muzik.flac", "02.21 Electric Funk.flac")

	enrichFromPath(srcDir, "/music", pathTags)
	assertPathTags(t, pathTags, "Teklife, Volume 3 The Architek", "Traxman", "Traxman", "2013")
}

func TestEnrichFromPathOutsideRoot(t *testing.T) {
	t.Parallel()

	srcDir := "/incoming/Ticklish/(2015) Ticklish Reboots Vol. 3"
	pathTags := makePathRelease(srcDir, "01 Track.flac", "02 Track.flac")

	enrichFromPath(srcDir, "/music", pathTags)
	assertPathTags(t, pathTags, "Ticklish Reboots Vol. 3", "Ticklish", "Ticklish", "2015")
}

func TestEnrichFromPathMultiDiscUsesReleaseDir(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Vangelis Katsoulis/(1990) Whispers Of Immorality"
	pathTags := makePathRelease(srcDir, "disc 1/01 Track.flac", "disc 2/01 Track.flac")

	enrichFromPath(srcDir, "/music", pathTags)
	assertPathTags(t, pathTags, "Whispers Of Immorality", "Vangelis Katsoulis", "Vangelis Katsoulis", "1990")
}

func TestEnrichFromPathOnlyFillsMissingTags(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Traxman/(2013) Teklife, Volume 3 The Architek"
	pathTags := makePathRelease(srcDir, "01 Track.flac")
	normtag.Set(pathTags[0].Tags, normtag.Album, "Existing Album")
	normtag.Set(pathTags[0].Tags, normtag.AlbumArtist, "Existing Album Artist")
	normtag.Set(pathTags[0].Tags, normtag.Artist, "Existing Artist")
	normtag.Set(pathTags[0].Tags, normtag.Date, "2014-01-01")

	enrichFromPath(srcDir, "/music", pathTags)
	assertPathTags(t, pathTags, "Existing Album", "Existing Album Artist", "Existing Artist", "2014-01-01")
}

func TestEnrichFromPathSkipsTrackArtistForVariousArtists(t *testing.T) {
	t.Parallel()

	for _, artistDir := range []string{"Various Artists", "Cajmere; Dajae"} {
		t.Run(artistDir, func(t *testing.T) {
			t.Parallel()

			srcDir := "/music/" + artistDir + "/(2018) Compilation"
			pathTags := makePathRelease(srcDir, "01 Track.flac")

			enrichFromPath(srcDir, "/music", pathTags)
			assertPathTags(t, pathTags, "Compilation", artistDir, "", "2018")
		})
	}
}

func TestEnrichFromPathNonStandardYear(t *testing.T) {
	t.Parallel()

	srcDir := "/music/DJ Rashad/(1) Ghetto City EP"
	pathTags := makePathRelease(srcDir, "01 Track.flac")

	enrichFromPath(srcDir, "/music", pathTags)
	assertPathTags(t, pathTags, "Ghetto City EP", "DJ Rashad", "DJ Rashad", "")
}

func TestEnrichFromPathIgnoresUnrecognisedLayout(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		srcDir string
		root   string
	}{
		{
			name:   "plain directory",
			srcDir: "/music/Some Folder",
			root:   "/music",
		},
		{
			name:   "path root itself",
			srcDir: "/music",
			root:   "/music",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pathTags := makePathRelease(tc.srcDir, "01 Track.flac")
			enrichFromPath(tc.srcDir, tc.root, pathTags)
			assertPathTags(t, pathTags, "", "", "", "")
		})
	}
}
