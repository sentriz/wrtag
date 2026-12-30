package fromfilename

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/tags/normtag"
)

type wantTrack struct {
	title, artist, track string
}

func makeRelease(fileNames ...string) []Track {
	tracks := make([]Track, 0, len(fileNames))
	for _, name := range fileNames {
		tracks = append(tracks, Track{
			Path: "/music/" + name,
			Tags: map[string][]string{},
		})
	}
	return tracks
}

func assertTracks(t *testing.T, tracks []Track, want []wantTrack) {
	t.Helper()

	require.Len(t, tracks, len(want))
	for i, w := range want {
		tags := tracks[i].Tags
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
			name: "track title dot separator",
			files: []string{
				"01. Song One.flac",
				"02. Song Two.flac",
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
			name: "bounded track prefix forms",
			files: []string{
				"track-01.flac",
				"track_2.flac",
			},
			want: []wantTrack{
				{title: "track-01", track: "1"},
				{title: "track_2", track: "2"},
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

			tracks := makeRelease(tc.files...)
			EnrichFromFilename(tracks, Config{})
			assertTracks(t, tracks, tc.want)
		})
	}
}

func TestEnrichFromFilenameUnicodeDashes(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01 – The Artist — Song One.flac",
		"02 – The Artist — Song Two.flac",
	)
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One", artist: "The Artist", track: "1"},
		{title: "Song Two", artist: "The Artist", track: "2"},
	})

	tracks = makeRelease("The Artist — Song One.flac", "The Artist – Song Two.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One", artist: "The Artist"},
		{title: "Song Two", artist: "The Artist"},
	})
}

func TestEnrichFromFilenamePreservesDashSuffixInTitle(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01 The Artist - Song One - live.flac",
		"02 The Artist - Song Two - studio.flac",
	)
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One - live", artist: "The Artist", track: "1"},
		{title: "Song Two - studio", artist: "The Artist", track: "2"},
	})

	tracks = makeRelease(
		"01 - The Artist - Song One - Pt. 2.flac",
		"02 - The Artist - Song Two - Pt. 3.flac",
	)
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One - Pt. 2", artist: "The Artist", track: "1"},
		{title: "Song Two - Pt. 3", artist: "The Artist", track: "2"},
	})

	tracks = makeRelease("The Artist - Song - Pt. 2.flac", "The Artist - Song - Pt. 3.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song - Pt. 2", artist: "The Artist"},
		{title: "Song - Pt. 3", artist: "The Artist"},
	})
}

func TestEnrichFromFilenameDigitLeadingTitles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		files []string
	}{
		{
			name:  "single 24K Magic",
			files: []string{"24K Magic.flac"},
		},
		{
			name:  "single 1979",
			files: []string{"1979.flac"},
		},
		{
			name:  "single 99 Luftballons",
			files: []string{"99 Luftballons.flac"},
		},
		{
			name:  "release with digit leading titles",
			files: []string{"Song A.flac", "24K Magic.flac", "99 Luftballons.flac", "Song B.flac"},
		},
		{
			name:  "invalid track length falls back to title",
			files: []string{"1979.flac", "Song Two.flac"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tracks := makeRelease(tc.files...)
			EnrichFromFilename(tracks, Config{})
			require.Len(t, tracks, len(tc.files))
			for i, name := range tc.files {
				title := name[:len(name)-len(".flac")]
				assert.Equal(t, title, normtag.Get(tracks[i].Tags, normtag.Title), "track %d title", i)
				assert.Empty(t, normtag.Get(tracks[i].Tags, normtag.TrackNumber), "track %d track number", i)
			}
		})
	}
}

func TestEnrichFromFilenameAbortsOnPartialNumberedPattern(t *testing.T) {
	t.Parallel()

	// "01" unambiguously looks like a numbered filename, while "Song Two"
	// does not, so the directory has mixed patterns and is left untouched.
	tracks := makeRelease("01.flac", "Song Two.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{{}, {}})
}

func TestEnrichFromFilenameTitleByArtistAmbiguity(t *testing.T) {
	t.Parallel()

	// A single file with " by " could be part of the title, not a title-artist
	// separator, so it stays a plain title.
	tracks := makeRelease("Stand by Me.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{{title: "Stand by Me"}})

	// Even across files, " by " is only trusted when the artist side agrees.
	tracks = makeRelease("Stand by Me.flac", "Stand by You.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Stand by Me"},
		{title: "Stand by You"},
	})
}

func TestEnrichFromFilenameCustomPattern(t *testing.T) {
	t.Parallel()

	custom, err := CompilePattern(`(?i)^(?P<title>.+?) ~ (?P<artist>.+)$`)
	require.NoError(t, err)
	cfg := DefaultConfig()
	cfg.Patterns = append([]*regexp.Regexp{custom}, cfg.Patterns...)

	tracks := makeRelease("Song One ~ The Artist.flac", "Song Two ~ The Artist.flac")
	EnrichFromFilename(tracks, cfg)
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One", artist: "The Artist"},
		{title: "Song Two", artist: "The Artist"},
	})
}

func TestCompilePatterns(t *testing.T) {
	t.Parallel()

	_, err := CompilePattern(`(?i)^(.+)$`)
	require.Error(t, err)

	_, err = CompilePattern(`(?i)^(?P<title>.+$`)
	require.Error(t, err)

	patterns, err := CompilePatterns([]string{`(?i)^(?P<track>\d+)\.\s+(?P<title>.+)$`})
	require.NoError(t, err)
	require.Len(t, patterns, 1)
}

func TestTrackNumbers(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"04.07 Apocalypse des animaux - generique.flac",
		"05.07 La petite fille de la mer.flac",
	)
	numbers, ok := TrackNumbers(tracks, Config{})
	require.True(t, ok)
	assert.Equal(t, "4", numbers[tracks[0].Path])
	assert.Equal(t, "5", numbers[tracks[1].Path])

	tracks = makeRelease("Song One.flac", "Song Two.flac")
	_, ok = TrackNumbers(tracks, Config{})
	assert.False(t, ok)

	tracks = makeRelease("01 - Duplicate.flac", "01 - Duplicate too.flac")
	_, ok = TrackNumbers(tracks, Config{})
	assert.False(t, ok)

	// Multi-disc directories may repeat track numbers in separate dirs.
	tracks = makeRelease(
		"disc 1/01 - Disc One First.flac",
		"disc 1/02 - Disc One Second.flac",
		"disc 2/01 - Disc Two First.flac",
		"disc 2/02 - Disc Two Second.flac",
	)
	numbers, ok = TrackNumbers(tracks, Config{})
	require.True(t, ok)
	assert.Equal(t, "1", numbers[tracks[0].Path])
	assert.Equal(t, "2", numbers[tracks[1].Path])
	assert.Equal(t, "1", numbers[tracks[2].Path])
	assert.Equal(t, "2", numbers[tracks[3].Path])

	// Out-of-range numbers are not track numbers.
	tracks = makeRelease("1979.flac", "02 - Song.flac")
	_, ok = TrackNumbers(tracks, Config{})
	assert.False(t, ok)

	// Bounded numbered fallback forms are accepted.
	tracks = makeRelease("track01.flac", "track 2.flac")
	numbers, ok = TrackNumbers(tracks, Config{})
	require.True(t, ok)
	assert.Equal(t, "1", numbers[tracks[0].Path])
	assert.Equal(t, "2", numbers[tracks[1].Path])
}

func TestParseTrackNumber(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		raw  string
		want string
		ok   bool
	}{
		{raw: "1", want: "1", ok: true},
		{raw: "01", want: "1", ok: true},
		{raw: "999", want: "999", ok: true},
		{raw: "0", ok: false},
		{raw: "1000", ok: false},
		{raw: "-1", ok: false},
		{raw: "abc", ok: false},
	} {
		got, ok := parseTrackNumber(tc.raw)
		assert.Equal(t, tc.ok, ok, tc.raw)
		assert.Equal(t, tc.want, got, tc.raw)
	}
}

// A single "A - B" filename has no evidence for whether it is artist-title or
// title-artist, so it is treated as artist-title. Swapped detection needs at
// least two files where one field is constant.
func TestEnrichFromFilenameSingleFileAmbiguous(t *testing.T) {
	t.Parallel()

	tracks := makeRelease("Song One - The Artist.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "The Artist", artist: "Song One"},
	})

	tracks = makeRelease("The Artist - Song One.flac")
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Song One", artist: "The Artist"},
	})
}

func TestEnrichFromFilenameAbortsMixedPatterns(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01 - The Artist - Song One.flac",
		"Song Two by The Artist.flac",
	)
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{{}, {}})
}

func TestEnrichFromFilenameAbortsWhenArtistAndTitleVary(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"Song One - Artist A.flac",
		"Song Two - Artist B.flac",
	)
	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{{}, {}})
}

func TestEnrichFromFilenameOnlyFillsMissingTags(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(tracks[0].Tags, normtag.Title, "Existing Title")
	normtag.Set(tracks[0].Tags, normtag.Artist, "Existing Artist")
	normtag.Set(tracks[0].Tags, normtag.TrackNumber, "7")
	normtag.Set(tracks[1].Tags, normtag.Artist, "Existing Artist")

	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Existing Title", artist: "Existing Artist", track: "7"},
		{title: "Song Two", artist: "Existing Artist", track: "2"},
	})
}

func TestEnrichFromFilenameSkipsWhenNoMissingTitles(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01 - The Artist - Song One.flac",
		"02 - The Artist - Song Two.flac",
	)
	normtag.Set(tracks[0].Tags, normtag.Title, "Song One")
	normtag.Set(tracks[1].Tags, normtag.Title, "Song Two")

	EnrichFromFilename(tracks, Config{})
	assert.Empty(t, normtag.Get(tracks[0].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(tracks[0].Tags, normtag.TrackNumber))
	assert.Empty(t, normtag.Get(tracks[1].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(tracks[1].Tags, normtag.TrackNumber))
}

func TestPropagateUniformReleaseTags(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"01.07 Apocalypse des animaux - generique.flac",
		"02.07 La petite fille de la mer.flac",
		"03.07 Le Singe bleu.flac",
	)
	normtag.Set(tracks[1].Tags, normtag.Title, "La petite fille de la mer")
	normtag.Set(tracks[1].Tags, normtag.TrackNumber, "2")
	normtag.Set(tracks[1].Tags, normtag.Album, "Album")
	normtag.Set(tracks[1].Tags, normtag.AlbumArtist, "Artist")
	normtag.Set(tracks[1].Tags, normtag.Artist, "Artist")
	normtag.Set(tracks[1].Tags, normtag.Date, "1973")

	EnrichFromFilename(tracks, Config{})
	PropagateReleaseTags(tracks)

	assertTracks(t, tracks, []wantTrack{
		{title: "Apocalypse des animaux - generique", artist: "Artist", track: "1"},
		{title: "La petite fille de la mer", artist: "Artist", track: "2"},
		{title: "Le Singe bleu", artist: "Artist", track: "3"},
	})
	for _, track := range tracks {
		assert.Equal(t, "Album", normtag.Get(track.Tags, normtag.Album))
		assert.Equal(t, "Artist", normtag.Get(track.Tags, normtag.AlbumArtist))
		assert.Equal(t, "1973", normtag.Get(track.Tags, normtag.Date))
	}
}

func TestPropagateReleaseTagsCompilationDoesNotSmearArtist(t *testing.T) {
	t.Parallel()

	tracks := makeRelease("01 Track.flac", "02 Track.flac", "03 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.Album, "Compilation")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtist, "Various Artists")
	normtag.Set(tracks[0].Tags, normtag.Artist, "Artist A")
	normtag.Set(tracks[0].Tags, normtag.ArtistCredit, "Artist A")

	PropagateReleaseTags(tracks)

	for i, track := range tracks {
		assert.Equal(t, "Compilation", normtag.Get(track.Tags, normtag.Album), "track %d album", i)
		assert.Equal(t, "Various Artists", normtag.Get(track.Tags, normtag.AlbumArtist), "track %d album artist", i)
	}
	assert.Equal(t, "Artist A", normtag.Get(tracks[0].Tags, normtag.Artist))
	assert.Equal(t, "Artist A", normtag.Get(tracks[0].Tags, normtag.ArtistCredit))
	assert.Empty(t, normtag.Get(tracks[1].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(tracks[1].Tags, normtag.ArtistCredit))
	assert.Empty(t, normtag.Get(tracks[2].Tags, normtag.Artist))
	assert.Empty(t, normtag.Get(tracks[2].Tags, normtag.ArtistCredit))
}

func TestPropagateReleaseTagsDoesNotSmearArtistWithoutAlbumArtist(t *testing.T) {
	t.Parallel()

	tracks := makeRelease("01 Track.flac", "02 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.Artist, "Artist A")
	normtag.Set(tracks[1].Tags, normtag.Artist, "Artist B")

	PropagateReleaseTags(tracks)

	assert.Equal(t, "Artist A", normtag.Get(tracks[0].Tags, normtag.Artist))
	assert.Equal(t, "Artist B", normtag.Get(tracks[1].Tags, normtag.Artist))
}

func TestPropagateReleaseTagsNonUniformFieldsNotFilled(t *testing.T) {
	t.Parallel()

	tracks := makeRelease("01 Track.flac", "02 Track.flac", "03 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtist, "Artist A")
	normtag.Set(tracks[1].Tags, normtag.AlbumArtist, "Artist B")

	PropagateReleaseTags(tracks)

	assert.Equal(t, "Artist A", normtag.Get(tracks[0].Tags, normtag.AlbumArtist))
	assert.Equal(t, "Artist B", normtag.Get(tracks[1].Tags, normtag.AlbumArtist))
	assert.Empty(t, normtag.Get(tracks[2].Tags, normtag.AlbumArtist))
	assert.Empty(t, normtag.Get(tracks[2].Tags, normtag.Artist))
}

func TestPropagateReleaseTagsMultiValueArtistFields(t *testing.T) {
	t.Parallel()

	tracks := makeRelease("01 Track.flac", "02 Track.flac")
	for i := range tracks {
		if i == 0 {
			normtag.Set(tracks[i].Tags, normtag.AlbumArtists, "Artist A", "Artist B")
			normtag.Set(tracks[i].Tags, normtag.AlbumArtistsCredit, "Credit A", "Credit B")
		}
	}

	PropagateReleaseTags(tracks)

	for i, track := range tracks {
		assert.Equal(t, []string{"Artist A", "Artist B"}, normtag.Values(track.Tags, normtag.AlbumArtists), "track %d album artists", i)
		assert.Equal(t, []string{"Credit A", "Credit B"}, normtag.Values(track.Tags, normtag.AlbumArtistsCredit), "track %d album artists credit", i)
		assert.Empty(t, normtag.Get(track.Tags, normtag.Artist), "track %d artist", i)
	}
}

func TestPropagateReleaseTagsSingleArtistFillSkipsVariousAndMultiArtist(t *testing.T) {
	t.Parallel()

	for _, albumArtist := range []string{"Various Artists", "Artist A; Artist B"} {
		t.Run(albumArtist, func(t *testing.T) {
			t.Parallel()

			tracks := makeRelease("01 Track.flac", "02 Track.flac")
			normtag.Set(tracks[0].Tags, normtag.AlbumArtist, albumArtist)

			PropagateReleaseTags(tracks)

			for i, track := range tracks {
				assert.Equal(t, albumArtist, normtag.Get(track.Tags, normtag.AlbumArtist), "track %d album artist", i)
				assert.Empty(t, normtag.Get(track.Tags, normtag.Artist), "track %d artist", i)
			}
		})
	}

	// AlbumArtists exposes multiple artists even if AlbumArtist string looks
	// single-valued, so no track artist is invented.
	tracks := makeRelease("01 Track.flac", "02 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtist, "Artist A")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtists, "Artist A", "Artist B")
	PropagateReleaseTags(tracks)
	for i, track := range tracks {
		assert.Empty(t, normtag.Get(track.Tags, normtag.Artist), "track %d artist", i)
	}

	// Non-uniform AlbumArtists values also mean multiple artists.
	tracks = makeRelease("01 Track.flac", "02 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtist, "Artist A")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtists, "Artist A")
	normtag.Set(tracks[1].Tags, normtag.AlbumArtists, "Artist B")
	PropagateReleaseTags(tracks)
	for i, track := range tracks {
		assert.Empty(t, normtag.Get(track.Tags, normtag.Artist), "track %d artist", i)
	}
}

func TestEnrichFromFilenameMultiDisc(t *testing.T) {
	t.Parallel()

	tracks := makeRelease(
		"disc 1/01 - The Artist - Disc One Song.flac",
		"disc 2/01 - The Artist - Disc Two Song.flac",
	)
	normtag.Set(tracks[0].Tags, normtag.DiscNumber, "1")
	normtag.Set(tracks[1].Tags, normtag.DiscNumber, "2")

	EnrichFromFilename(tracks, Config{})
	assertTracks(t, tracks, []wantTrack{
		{title: "Disc One Song", artist: "The Artist", track: "1"},
		{title: "Disc Two Song", artist: "The Artist", track: "1"},
	})
	assert.Equal(t, "1", normtag.Get(tracks[0].Tags, normtag.DiscNumber))
	assert.Equal(t, "2", normtag.Get(tracks[1].Tags, normtag.DiscNumber))
}

func makePathRelease(srcDir string, fileNames ...string) []Track {
	tracks := make([]Track, 0, len(fileNames))
	for _, name := range fileNames {
		tracks = append(tracks, Track{
			Path: srcDir + "/" + name,
			Tags: map[string][]string{},
		})
	}
	return tracks
}

func assertPathTags(t *testing.T, tracks []Track, wantAlbum, wantAlbumArtist, wantArtist, wantDate string) {
	t.Helper()
	for i, track := range tracks {
		assert.Equal(t, wantAlbum, normtag.Get(track.Tags, normtag.Album), "track %d album", i)
		assert.Equal(t, wantAlbumArtist, normtag.Get(track.Tags, normtag.AlbumArtist), "track %d album artist", i)
		assert.Equal(t, wantArtist, normtag.Get(track.Tags, normtag.Artist), "track %d artist", i)
		assert.Equal(t, wantDate, normtag.Get(track.Tags, normtag.Date), "track %d date", i)
	}
}

func TestEnrichFromPathStandardLayout(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Traxman/(2013) Teklife, Volume 3 The Architek"
	tracks := makePathRelease(srcDir, "01.21 Buddha Muzik.flac", "02.21 Electric Funk.flac")

	EnrichFromPath(srcDir, "/music", tracks)
	assertPathTags(t, tracks, "Teklife, Volume 3 The Architek", "Traxman", "Traxman", "2013")
}

func TestEnrichFromPathOutsideRootDoesNotInventArtist(t *testing.T) {
	t.Parallel()

	srcDir := "/incoming/Ticklish/(2015) Ticklish Reboots Vol. 3"
	tracks := makePathRelease(srcDir, "01 Track.flac", "02 Track.flac")

	EnrichFromPath(srcDir, "/music", tracks)
	assertPathTags(t, tracks, "Ticklish Reboots Vol. 3", "", "", "2015")
}

func TestEnrichFromPathDownloadsRootDoesNotInventArtist(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		srcDir string
		root   string
	}{
		{
			name:   "outside root",
			srcDir: "/downloads/(2013) Album",
			root:   "/music",
		},
		{
			name:   "path root is downloads",
			srcDir: "/downloads/(2013) Album",
			root:   "/downloads",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tracks := makePathRelease(tc.srcDir, "01 Track.flac")
			EnrichFromPath(tc.srcDir, tc.root, tracks)
			assertPathTags(t, tracks, "Album", "", "", "2013")
		})
	}
}

func TestEnrichFromPathIntermediateDirectoriesDoNotInventArtist(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		srcDir string
		root   string
	}{
		{
			name:   "extra intermediate directory inside root",
			srcDir: "/music/Traxman/Type/(2013) Album",
			root:   "/music",
		},
		{
			name:   "single release component inside root",
			srcDir: "/music/(2013) Album",
			root:   "/music",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tracks := makePathRelease(tc.srcDir, "01 Track.flac")
			EnrichFromPath(tc.srcDir, tc.root, tracks)
			assertPathTags(t, tracks, "Album", "", "", "2013")
		})
	}
}

func TestEnrichFromPathMultiDiscUsesReleaseDir(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Vangelis Katsoulis/(1990) Whispers Of Immorality"
	tracks := makePathRelease(srcDir, "disc 1/01 Track.flac", "disc 2/01 Track.flac")

	EnrichFromPath(srcDir, "/music", tracks)
	assertPathTags(t, tracks, "Whispers Of Immorality", "Vangelis Katsoulis", "Vangelis Katsoulis", "1990")
}

func TestEnrichFromPathOnlyFillsMissingTags(t *testing.T) {
	t.Parallel()

	srcDir := "/music/Traxman/(2013) Teklife, Volume 3 The Architek"
	tracks := makePathRelease(srcDir, "01 Track.flac")
	normtag.Set(tracks[0].Tags, normtag.Album, "Existing Album")
	normtag.Set(tracks[0].Tags, normtag.AlbumArtist, "Existing Album Artist")
	normtag.Set(tracks[0].Tags, normtag.Artist, "Existing Artist")
	normtag.Set(tracks[0].Tags, normtag.Date, "2014-01-01")

	EnrichFromPath(srcDir, "/music", tracks)
	assertPathTags(t, tracks, "Existing Album", "Existing Album Artist", "Existing Artist", "2014-01-01")
}

func TestEnrichFromPathSkipsTrackArtistForVariousArtists(t *testing.T) {
	t.Parallel()

	for _, artistDir := range []string{"Various Artists", "Cajmere; Dajae"} {
		t.Run(artistDir, func(t *testing.T) {
			t.Parallel()

			srcDir := "/music/" + artistDir + "/(2018) Compilation"
			tracks := makePathRelease(srcDir, "01 Track.flac")

			EnrichFromPath(srcDir, "/music", tracks)
			assertPathTags(t, tracks, "Compilation", artistDir, "", "2018")
		})
	}
}

func TestEnrichFromPathNonStandardYear(t *testing.T) {
	t.Parallel()

	srcDir := "/music/DJ Rashad/(1) Ghetto City EP"
	tracks := makePathRelease(srcDir, "01 Track.flac")

	EnrichFromPath(srcDir, "/music", tracks)
	assertPathTags(t, tracks, "Ghetto City EP", "DJ Rashad", "DJ Rashad", "")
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
		{
			name:   "custom album year layout",
			srcDir: "/music/Traxman/Album (2013)",
			root:   "/music",
		},
		{
			name:   "custom bracketed year layout",
			srcDir: "/music/Traxman/[2013] Album",
			root:   "/music",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tracks := makePathRelease(tc.srcDir, "01 Track.flac")
			EnrichFromPath(tc.srcDir, tc.root, tracks)
			assertPathTags(t, tracks, "", "", "", "")
		})
	}
}

func TestInferDiscNumbersFromAlbumSuffix(t *testing.T) {
	t.Parallel()

	t.Run("fills missing disc from observed album suffix", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease(
			"disc1/01.03 One.flac",
			"disc1/02.03 Two.flac",
			"disc1/01.03 Four.flac",
			"disc1/01.03 Five.flac",
		)
		normtag.Set(tracks[0].Tags, normtag.Album, "13 CDs")
		normtag.Set(tracks[0].Tags, normtag.DiscNumber, "1")
		normtag.Set(tracks[1].Tags, normtag.Album, "13 CDs")
		normtag.Set(tracks[1].Tags, normtag.DiscNumber, "1")
		normtag.Set(tracks[2].Tags, normtag.Album, "13 CDs (disc 4)")
		normtag.Set(tracks[3].Tags, normtag.Album, "13 CDs (disc 5)")

		InferDiscNumbers(tracks)

		assert.Equal(t, "1", normtag.Get(tracks[0].Tags, normtag.DiscNumber))
		assert.Equal(t, "1", normtag.Get(tracks[1].Tags, normtag.DiscNumber))
		assert.Equal(t, "4", normtag.Get(tracks[2].Tags, normtag.DiscNumber))
		assert.Equal(t, "5", normtag.Get(tracks[3].Tags, normtag.DiscNumber))
		// Album tags are never rewritten.
		assert.Equal(t, "13 CDs (disc 4)", normtag.Get(tracks[2].Tags, normtag.Album))
		assert.Equal(t, "13 CDs (disc 5)", normtag.Get(tracks[3].Tags, normtag.Album))
	})

	t.Run("never overwrites an existing disc number", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01 Track.flac", "02 Track.flac")
		normtag.Set(tracks[0].Tags, normtag.Album, "13 CDs (disc 4)")
		normtag.Set(tracks[0].Tags, normtag.DiscNumber, "9")
		normtag.Set(tracks[1].Tags, normtag.Album, "13 CDs")
		normtag.Set(tracks[1].Tags, normtag.DiscNumber, "1")

		InferDiscNumbers(tracks)
		assert.Equal(t, "9", normtag.Get(tracks[0].Tags, normtag.DiscNumber))
	})

	t.Run("supports disc disk and cd case insensitively", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			album string
			want  string
		}{
			{album: "Album (disc 2)", want: "2"},
			{album: "Album (Disk 3)", want: "3"},
			{album: "Album (CD 4)", want: "4"},
			{album: "Album (disc 05)", want: "5"},
		} {
			t.Run(tc.album, func(t *testing.T) {
				t.Parallel()

				tracks := makeRelease("01 Track.flac", "02 Track.flac")
				normtag.Set(tracks[0].Tags, normtag.Album, tc.album)
				normtag.Set(tracks[1].Tags, normtag.Album, "Album")
				InferDiscNumbers(tracks)
				assert.Equal(t, tc.want, normtag.Get(tracks[0].Tags, normtag.DiscNumber))
			})
		}
	})

	t.Run("uses sibling suffix with a distinct disc", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01 Track.flac", "02 Track.flac")
		normtag.Set(tracks[0].Tags, normtag.Album, "Box Set (disc 1)")
		normtag.Set(tracks[1].Tags, normtag.Album, "Box Set (disc 2)")

		InferDiscNumbers(tracks)
		assert.Equal(t, "1", normtag.Get(tracks[0].Tags, normtag.DiscNumber))
		assert.Equal(t, "2", normtag.Get(tracks[1].Tags, normtag.DiscNumber))
	})

	t.Run("uses sibling real disc number as evidence", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01 Track.flac", "02 Track.flac")
		normtag.Set(tracks[0].Tags, normtag.Album, "Box Set (disc 4)")
		normtag.Set(tracks[1].Tags, normtag.Album, "Different Album")
		normtag.Set(tracks[1].Tags, normtag.DiscNumber, "1")

		InferDiscNumbers(tracks)
		assert.Equal(t, "4", normtag.Get(tracks[0].Tags, normtag.DiscNumber))
	})

	t.Run("leaves lone track without sibling evidence untouched", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01 Track.flac")
		normtag.Set(tracks[0].Tags, normtag.Album, "Album (disc 2)")

		InferDiscNumbers(tracks)
		assert.Empty(t, normtag.Get(tracks[0].Tags, normtag.DiscNumber))
	})

	t.Run("leaves unrelated sibling album untouched", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01 Track.flac", "02 Track.flac")
		normtag.Set(tracks[0].Tags, normtag.Album, "Album A (disc 2)")
		normtag.Set(tracks[1].Tags, normtag.Album, "Album B")

		InferDiscNumbers(tracks)
		assert.Empty(t, normtag.Get(tracks[0].Tags, normtag.DiscNumber))
	})

	t.Run("rejects malformed or out of range suffix", func(t *testing.T) {
		t.Parallel()

		for _, album := range []string{
			"Album (disc 0)",
			"Album (disc 1000)",
			"Album (disc)",
			"Album (disc x)",
			"Album disc 2",
		} {
			t.Run(album, func(t *testing.T) {
				t.Parallel()

				tracks := makeRelease("01 Track.flac", "02 Track.flac")
				normtag.Set(tracks[0].Tags, normtag.Album, album)
				normtag.Set(tracks[1].Tags, normtag.Album, "Other")
				normtag.Set(tracks[1].Tags, normtag.DiscNumber, "1")

				InferDiscNumbers(tracks)
				assert.Empty(t, normtag.Get(tracks[0].Tags, normtag.DiscNumber))
			})
		}
	})
}

func TestTrackNumbersFlatMultiDisc(t *testing.T) {
	t.Parallel()

	t.Run("duplicate numbers accepted across known discs", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease(
			"01.03 Disc One First.flac",
			"02.03 Disc One Second.flac",
			"01.05 Disc Two First.flac",
			"02.05 Disc Two Second.flac",
		)
		normtag.Set(tracks[0].Tags, normtag.DiscNumber, "1")
		normtag.Set(tracks[1].Tags, normtag.DiscNumber, "1")
		normtag.Set(tracks[2].Tags, normtag.DiscNumber, "2")
		normtag.Set(tracks[3].Tags, normtag.DiscNumber, "2")

		numbers, ok := TrackNumbers(tracks, Config{})
		require.True(t, ok)
		assert.Equal(t, "1", numbers[tracks[0].Path])
		assert.Equal(t, "2", numbers[tracks[1].Path])
		assert.Equal(t, "1", numbers[tracks[2].Path])
		assert.Equal(t, "2", numbers[tracks[3].Path])
	})

	t.Run("inferred discs allow duplicate filename numbers", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease(
			"01.03 Disc One First.flac",
			"01.03 Disc Four First.flac",
			"01.03 Disc Five First.flac",
		)
		normtag.Set(tracks[0].Tags, normtag.Album, "13 CDs")
		normtag.Set(tracks[0].Tags, normtag.DiscNumber, "1")
		normtag.Set(tracks[1].Tags, normtag.Album, "13 CDs (disc 4)")
		normtag.Set(tracks[2].Tags, normtag.Album, "13 CDs (disc 5)")

		InferDiscNumbers(tracks)
		numbers, ok := TrackNumbers(tracks, Config{})
		require.True(t, ok)
		assert.Equal(t, "1", numbers[tracks[0].Path])
		assert.Equal(t, "1", numbers[tracks[1].Path])
		assert.Equal(t, "1", numbers[tracks[2].Path])
	})

	t.Run("duplicates with unknown disc remain ambiguous", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01.03 Known Disc.flac", "01.03 Unknown Disc.flac")
		normtag.Set(tracks[0].Tags, normtag.DiscNumber, "1")

		_, ok := TrackNumbers(tracks, Config{})
		assert.False(t, ok)
	})

	t.Run("duplicates without any disc information remain ambiguous", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01.03 First.flac", "01.03 Second.flac")
		_, ok := TrackNumbers(tracks, Config{})
		assert.False(t, ok)
	})

	t.Run("single disc unique numbers still accepted", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease("01.03 First.flac", "02.03 Second.flac")
		numbers, ok := TrackNumbers(tracks, Config{})
		require.True(t, ok)
		assert.Equal(t, "1", numbers[tracks[0].Path])
		assert.Equal(t, "2", numbers[tracks[1].Path])
	})

	t.Run("subdirectory multi-disc duplicates still accepted", func(t *testing.T) {
		t.Parallel()

		tracks := makeRelease(
			"disc 1/01.03 First.flac",
			"disc 2/01.03 Second.flac",
		)
		numbers, ok := TrackNumbers(tracks, Config{})
		require.True(t, ok)
		assert.Equal(t, "1", numbers[tracks[0].Path])
		assert.Equal(t, "1", numbers[tracks[1].Path])
	})
}
