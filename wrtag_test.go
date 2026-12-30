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

func TestArtistCreditKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		local string
		names []string
		equal bool
	}{
		{
			name:  "order, slashes and commas",
			local: "Takashi Mizutani / Arthur Doyle / Sabu Toyozumi",
			names: []string{"Arthur Doyle", "Takashi Mizutani", "Sabu Toyozumi"},
			equal: true,
		},
		{
			name:  "w/ and commas",
			local: "Arthur Doyle W/ Takashi Mizutani, Sabu Toyozumi",
			names: []string{"Arthur Doyle", "Takashi Mizutani", "Sabu Toyozumi"},
			equal: true,
		},
		{
			name:  "feat and ampersand",
			local: "Artist & Guest",
			names: []string{"Artist feat. Guest"},
			equal: true,
		},
		{
			name:  "comma in single artist name",
			local: "Earth, Wind & Fire",
			names: []string{"Earth, Wind & Fire"},
			equal: true,
		},
		{
			name:  "different name with comma",
			local: "Earth, Wind & Fire",
			names: []string{"Earth, Wind & Water"},
			equal: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			localKey := artistCreditKeyFromString(tt.local)
			mbKey := artistCreditKeyFromNames(tt.names)
			if tt.equal {
				assert.Equal(t, mbKey, localKey)
			} else {
				assert.NotEqual(t, mbKey, localKey)
			}
		})
	}
}

func testCredit(name, joinPhrase string) musicbrainz.ArtistCredit {
	return musicbrainz.ArtistCredit{
		Name:       name,
		JoinPhrase: joinPhrase,
		Artist:     musicbrainz.Artist{Name: name},
	}
}

func testCreditsFromNames(names []string) []musicbrainz.ArtistCredit {
	credits := make([]musicbrainz.ArtistCredit, 0, len(names))
	for i, name := range names {
		joinPhrase := ""
		if i < len(names)-1 {
			joinPhrase = ", "
		}
		credits = append(credits, testCredit(name, joinPhrase))
	}
	return credits
}

func testReleaseTags(albumArtist, trackArtist string, releaseArtists, trackArtists []musicbrainz.ArtistCredit) (*musicbrainz.Release, []musicbrainz.Track, []map[string][]string) {
	release := &musicbrainz.Release{
		Title:   "Release",
		Artists: releaseArtists,
		LabelInfo: []musicbrainz.LabelInfo{{
			Label:         musicbrainz.Label{Name: "Label"},
			CatalogNumber: "CAT",
		}},
		Media: []musicbrainz.Media{{Format: "CD"}},
	}
	tracks := []musicbrainz.Track{{Title: "Track", Artists: trackArtists}}
	tagFiles := []map[string][]string{{
		normtag.Album:        {"Release"},
		normtag.AlbumArtist:  {albumArtist},
		normtag.Label:        {"Label"},
		normtag.CatalogueNum: {"CAT"},
		normtag.MediaFormat:  {"CD"},
		normtag.Artist:       {trackArtist},
		normtag.Title:        {"Track"},
	}}
	return release, tracks, tagFiles
}

func TestDiffReleaseArtistCreditNormalisation(t *testing.T) {
	t.Parallel()

	const localCredit = "Takashi Mizutani / Arthur Doyle / Sabu Toyozumi"
	mbCredits := []musicbrainz.ArtistCredit{
		testCredit("Arthur Doyle", " W/ "),
		testCredit("Takashi Mizutani", ", "),
		testCredit("Sabu Toyozumi", ""),
	}
	release, tracks, tagFiles := testReleaseTags(localCredit, localCredit, mbCredits, mbCredits)

	score, diffs := DiffRelease(nil, release, tracks, tagFiles)
	assert.InDelta(t, 100.0, score, 0)

	var artistDiff, trackDiff *Diff
	for i := range diffs {
		switch diffs[i].Field {
		case "artist":
			artistDiff = &diffs[i]
		case "track 1":
			trackDiff = &diffs[i]
		}
	}
	require.NotNil(t, artistDiff)
	require.NotNil(t, trackDiff)
	assert.False(t, artistDiff.Equal, "raw artist strings differ, display diff should stay textual")
	assert.False(t, trackDiff.Equal, "raw track strings differ, display diff should stay textual")
	assert.NotEmpty(t, artistDiff.Before)
	assert.NotEmpty(t, artistDiff.After)
}

func TestDiffReleaseArtistCreditDifferencesPenalise(t *testing.T) {
	t.Parallel()

	const localCredit = "Takashi Mizutani / Arthur Doyle / Sabu Toyozumi"

	tests := []struct {
		name     string
		mbNames  []string
		maxScore float64
	}{
		{
			name:     "different artist name",
			mbNames:  []string{"Arthur Doyle", "Takashi Mizutani", "Miles Davis"},
			maxScore: 90,
		},
		{
			name:     "missing artist",
			mbNames:  []string{"Arthur Doyle", "Takashi Mizutani"},
			maxScore: 90,
		},
		{
			name:     "extra artist",
			mbNames:  []string{"Arthur Doyle", "Takashi Mizutani", "Sabu Toyozumi", "John Zorn"},
			maxScore: 95,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mbCredits := testCreditsFromNames(tt.mbNames)
			albumArtist := musicbrainz.ArtistsString(mbCredits)
			release, tracks, tagFiles := testReleaseTags(albumArtist, localCredit, mbCredits, mbCredits)
			score, _ := DiffRelease(nil, release, tracks, tagFiles)
			assert.Less(t, score, tt.maxScore)
			assert.Less(t, score, 100.0)
		})
	}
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
