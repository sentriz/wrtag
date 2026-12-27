package wrtag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags/normtag"
)

// ⚠️ Note, core wrtag functionality is tested from ./cmd/wrtag/

func TestDiffer(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	diff(1, "x", "aaaaa", "aaaaa")
	diff(1, "x", "aaaaa", "aaaaX")
	assert.InEpsilon(t, 90.0, score, 0) // 9 of 10 chars the same
}

func TestDiffWeightsLowerBound(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	// all the same, but label/catalogue num mismatch
	diff(0, "label", "Columbia", "uh some other label")
	diff(0, "catalogue num", "Columbia", "not the same catalogue num")

	diff(1, "track 1", "The Day I Met God", "The Day I Met God")
	diff(1, "track 2", "Catholic Day", "Catholic Day")
	diff(1, "track 3", "Nine Plan Failed", "Nine Plan Failed")
	diff(1, "track 4", "Family of Noise", "Family of Noise")
	diff(1, "track 5", "Digital Tenderness", "Digital Tenderness")

	// but that's fine since we gave those 0 weight
	assert.InEpsilon(t, 100.0, score, 0)
}

func TestDiffWeightsUpperBound(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	// all the same, but label/catalogue num mismatch
	diff(2, "label", "Columbia", "uh some other label")
	diff(2, "catalogue num", "Columbia", "not the same catalogue num")

	diff(1, "track 1", "The Day I Met God", "The Day I Met God")
	diff(1, "track 2", "Catholic Day", "Catholic Day")
	diff(1, "track 3", "Nine Plan Failed", "Nine Plan Failed")
	diff(1, "track 4", "Family of Noise", "Family of Noise")
	diff(1, "track 5", "Digital Tenderness", "Digital Tenderness")

	// bad score since we really care about label / catalogue num
	assert.InDelta(t, 32.0, score, 1)
}

func TestDiffNorm(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	diff(1, "label", "Columbia", "COLUMBIA")
	diff(1, "catalogue num", "CLO LP 3", "CLOLP3")

	require.InEpsilon(t, 100.0, score, 0) // we don't care about case or spaces
}

func TestDiffIgnoreMissing(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	diff(1, "label", "", "COLUMBIA")
	diff(1, "catalogue num", "CLO LP 3", "CLOLP3")

	assert.InEpsilon(t, 100.0, score, 0)
}

// https://github.com/sentriz/wrtag/issues/99
func TestNegativeScore(t *testing.T) {
	t.Parallel()

	var score float64
	diff := Differ(&score)

	diff(1, "release", "Moon Boots", "Moon Boots")
	diff(1, "artist", "Bird Bear Hare and Fish", "BBHF")
	diff(1, "label", "", "SME Records")
	diff(1, "catalogue num", "", "SECL-2324")
	diff(1, "upc", "", "4547366368383")
	diff(1, "media format", "", "CD")

	diff(1, "track 1", "Bird Bear Hare and Fish – ウクライナ", "BBHF – ウクライナ")
	diff(1, "track 2", "Bird Bear Hare and Fish – ライカ", "BBHF – ライカ")
	diff(1, "track 3", "Bird Bear Hare and Fish – ダッシュボード", "BBHF – ダッシュボード")
	diff(1, "track 4", "Bird Bear Hare and Fish – レプリカント", "BBHF – レプリカント")
	diff(1, "track 5", "Bird Bear Hare and Fish – Hearts", "BBHF – Hearts")
	diff(1, "track 6", "Bird Bear Hare and Fish – 夏の光", "BBHF – 夏の光")
	diff(1, "track 7", "Bird Bear Hare and Fish – ページ", "BBHF – ページ")
	diff(1, "track 8", "Bird Bear Hare and Fish – Wake Up", "BBHF – Wake Up")
	diff(1, "track 9", "Bird Bear Hare and Fish – Different", "BBHF – Different")
	diff(1, "track 10", "Bird Bear Hare and Fish – 骨の音", "BBHF – 骨の音")
	diff(1, "track 11", "Bird Bear Hare and Fish – 次の火", "BBHF – 次の火")
	diff(1, "track 12", "Bird Bear Hare and Fish – Work", "BBHF – Work")

	assert.InEpsilon(t, 37, score, 1)
}

func TestDiffNormText(t *testing.T) {
	t.Parallel()

	assert.Empty(t, diffNormText(""))
	assert.Empty(t, diffNormText(" "))
	assert.Equal(t, "123", diffNormText(" 1!2!3 "))
	assert.Equal(t, "séan", diffNormText("SÉan"))
	assert.Equal(t, "hello世界", diffNormText("~~ 【 Hello, 世界。 】~~ 😉"))
}

func TestIsNonFatalError(t *testing.T) {
	t.Parallel()

	assert.True(t, IsNonFatalError(ErrScoreTooLow))
	assert.True(t, IsNonFatalError(ErrTrackCountMismatch))
	assert.False(t, IsNonFatalError(ErrNoTracks))
	assert.False(t, IsNonFatalError(ErrNotSortable))
	assert.False(t, IsNonFatalError(ErrSelfCopy))
}

func TestNewDirContext(t *testing.T) {
	t.Parallel()

	dc := NewDirContext()
	assert.NotNil(t, dc.knownDestPaths)
	assert.Empty(t, dc.knownDestPaths)
}

func TestMoveCanModifyDest(t *testing.T) {
	t.Parallel()

	move := NewMove(false)
	assert.True(t, move.CanModifyDest())

	dryRunMove := NewMove(true)
	assert.False(t, dryRunMove.CanModifyDest())
}

func TestCopyCanModifyDest(t *testing.T) {
	t.Parallel()

	cpy := NewCopy(false)
	assert.True(t, cpy.CanModifyDest())

	dryRunCopy := NewCopy(true)
	assert.False(t, dryRunCopy.CanModifyDest())
}

func TestReflinkCanModifyDest(t *testing.T) {
	t.Parallel()

	reflink := NewReflink(false)
	assert.True(t, reflink.CanModifyDest())

	dryRunReflink := NewReflink(true)
	assert.False(t, dryRunReflink.CanModifyDest())
}

func TestWriteReleaseUsesEnglishArtistAliases(t *testing.T) {
	t.Parallel()

	toyBox := musicbrainz.Artist{
		ID:       "toybox-id",
		Name:     "といぼっくす",
		SortName: "といぼっくす",
		Aliases: []musicbrainz.Alias{
			{Name: "The Toy Box", Locale: "en", Primary: true},
		},
	}
	jamesBrown := musicbrainz.Artist{
		ID:       "james-brown-id",
		Name:     "James Brown",
		SortName: "Brown, James",
		Aliases: []musicbrainz.Alias{
			{Name: "James Joseph Brown", Locale: "en", Primary: true},
		},
	}
	fallback := musicbrainz.Artist{
		ID:       "fallback-id",
		Name:     "二度寝",
		SortName: "二度寝",
		Aliases: []musicbrainz.Alias{
			{Name: "Nidone", Locale: "en"},
		},
	}
	credits := []musicbrainz.ArtistCredit{
		{Name: "といぼっくす", JoinPhrase: " & ", Artist: toyBox},
		{Name: "James Brown", JoinPhrase: " feat. ", Artist: jamesBrown},
		{Name: "二度寝", Artist: fallback},
	}

	track := musicbrainz.Track{
		ID:       "track-id",
		Title:    "Track",
		Position: 1,
		Artists:  credits,
	}
	track.Recording.ID = "recording-id"

	release := &musicbrainz.Release{
		ID:      "release-id",
		Title:   "Acoustic YMO",
		Artists: credits,
		LabelInfo: []musicbrainz.LabelInfo{{
			Label:         musicbrainz.Label{Name: "Label"},
			CatalogNumber: "CAT",
		}},
		Media: []musicbrainz.Media{{
			Position:   1,
			TrackCount: 1,
			Format:     "CD",
			Tracks:     []musicbrainz.Track{track},
		}},
	}

	dest := map[string][]string{}
	WriteRelease(dest, release, musicbrainz.AnyLabelInfo(release), nil, &release.Media[0], &track)

	const expectedCredit = "The Toy Box & James Brown feat. Nidone"
	for _, tag := range []string{
		normtag.AlbumArtist,
		normtag.Artist,
		normtag.AlbumArtistCredit,
		normtag.ArtistCredit,
	} {
		assert.Equal(t, expectedCredit, normtag.Get(dest, tag), tag)
	}

	expectedNames := []string{"The Toy Box", "James Brown", "Nidone"}
	for _, tag := range []string{
		normtag.AlbumArtists,
		normtag.Artists,
		normtag.AlbumArtistsCredit,
		normtag.ArtistsCredit,
	} {
		assert.Equal(t, expectedNames, normtag.Values(dest, tag), tag)
	}

	assert.Equal(t, "release-id", normtag.Get(dest, normtag.MusicBrainzReleaseID))
	assert.Equal(t, "track-id", normtag.Get(dest, normtag.MusicBrainzTrackID))
	assert.Equal(t, "recording-id", normtag.Get(dest, normtag.MusicBrainzRecordingID))
	expectedIDs := []string{"toybox-id", "james-brown-id", "fallback-id"}
	assert.Equal(t, expectedIDs, normtag.Values(dest, normtag.MusicBrainzAlbumArtistID))
	assert.Equal(t, expectedIDs, normtag.Values(dest, normtag.MusicBrainzArtistID))
}

func TestDiffReleaseUsesEnglishArtistAliases(t *testing.T) {
	t.Parallel()

	artist := musicbrainz.Artist{
		Name: "といぼっくす",
		Aliases: []musicbrainz.Alias{
			{Name: "The Toy Box", Locale: "en", Primary: true},
		},
	}
	credits := []musicbrainz.ArtistCredit{{Name: "といぼっくす", Artist: artist}}
	release := &musicbrainz.Release{
		Title:   "Acoustic YMO",
		Artists: credits,
		Barcode: "123",
		LabelInfo: []musicbrainz.LabelInfo{{
			Label:         musicbrainz.Label{Name: "Label"},
			CatalogNumber: "CAT",
		}},
		Media: []musicbrainz.Media{{Format: "CD"}},
	}
	track := musicbrainz.Track{Title: "Track", Artists: credits}
	tagFiles := []map[string][]string{{
		normtag.Album:        {"Acoustic YMO"},
		normtag.AlbumArtist:  {"The Toy Box"},
		normtag.Label:        {"Label"},
		normtag.CatalogueNum: {"CAT"},
		normtag.Barcode:      {"123"},
		normtag.MediaFormat:  {"CD"},
		normtag.Artist:       {"The Toy Box"},
		normtag.Title:        {"Track"},
	}}

	score, diffs := DiffRelease(nil, release, []musicbrainz.Track{track}, tagFiles)
	assert.InDelta(t, 100, score, 0)

	var foundArtist, foundTrack bool
	for _, d := range diffs {
		switch d.Field {
		case "artist":
			foundArtist = true
			assert.True(t, d.Equal)
		case "track 1":
			foundTrack = true
			assert.True(t, d.Equal)
		}
	}
	assert.True(t, foundArtist)
	assert.True(t, foundTrack)
}
