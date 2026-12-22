package wrtag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/addon"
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

func TestDiffReleaseRecordingIDWeight(t *testing.T) {
	t.Parallel()

	makeRelease := func(recordingID string) *musicbrainz.Release {
		release := &musicbrainz.Release{
			Title: "Album",
			Artists: []musicbrainz.ArtistCredit{{
				Name:   "Artist",
				Artist: musicbrainz.Artist{Name: "Artist"},
			}},
		}
		media := musicbrainz.Media{Position: 1, TrackCount: 1, Format: "Digital Media"}
		track := musicbrainz.Track{
			ID:       "track-1",
			Position: 1,
			Title:    "Song",
			Artists: []musicbrainz.ArtistCredit{{
				Name:   "Artist",
				Artist: musicbrainz.Artist{Name: "Artist"},
			}},
		}
		track.Recording.ID = recordingID
		media.Tracks = []musicbrainz.Track{track}
		release.Media = []musicbrainz.Media{media}
		return release
	}
	tagFiles := []map[string][]string{{
		normtag.Album:       {"Album"},
		normtag.AlbumArtist: {"Artist"},
		normtag.Artist:      {"Artist"},
		normtag.Title:       {"Song"},
	}}
	trackRecordingIDs := [][]string{{"rec-match"}}

	matching := makeRelease("rec-match")
	matchingTracks := releaseTracks(matching.Media)
	matchingScore, _ := diffRelease(nil, matching, mapFunc(matchingTracks, func(_ int, tm releaseTrack) musicbrainz.Track { return tm.track }), tagFiles, trackRecordingIDs)
	assert.InDelta(t, 100, matchingScore, 0)

	other := makeRelease("rec-other")
	otherTracks := releaseTracks(other.Media)
	otherScore, _ := diffRelease(nil, other, mapFunc(otherTracks, func(_ int, tm releaseTrack) musicbrainz.Track { return tm.track }), tagFiles, trackRecordingIDs)
	assert.InDelta(t, 100.0/(1+recordingIDWeight), otherScore, 0)
	assert.Less(t, otherScore, matchingScore)
}

func TestMergeCandidates(t *testing.T) {
	t.Parallel()

	first := &musicbrainz.Release{ID: "rel-a"}
	second := &musicbrainz.Release{ID: "rel-a"}
	third := &musicbrainz.Release{ID: "rel-b"}

	merged := mergeCandidates([]addon.Candidate{
		{Release: first},
		{Release: nil},
		{Release: second, TrackRecordingIDs: [][]string{{"rec-1"}, {"rec-2"}}},
		{Release: first, TrackRecordingIDs: [][]string{{"rec-1", "rec-3"}}},
		{Release: third},
	})
	require.Len(t, merged, 2)
	assert.Same(t, first, merged[0].Release)
	assert.Equal(t, [][]string{{"rec-1", "rec-3"}, {"rec-2"}}, merged[0].TrackRecordingIDs)
	assert.Same(t, third, merged[1].Release)
}
