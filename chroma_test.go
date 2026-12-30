package wrtag

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags/normtag"
)

func TestApplyChromaLookupResult(t *testing.T) {
	t.Parallel()

	var match chromaMatch
	applyChromaLookupResult(&match, []acoustid.LookupResult{
		{ID: "low", Score: 0.49, Recordings: []acoustid.Recording{{ID: "rec-low"}}},
		{
			ID:    "best",
			Score: 0.8,
			Recordings: []acoustid.Recording{
				{ID: "rec-1", Releases: []acoustid.Release{{ID: "rel-1"}, {ID: "rel-2"}}},
				{ID: "rec-1", Releases: []acoustid.Release{{ID: "rel-1"}}},
			},
		},
		{
			ID:         "lower",
			Score:      0.7,
			Recordings: []acoustid.Recording{{ID: "rec-other", Releases: []acoustid.Release{{ID: "rel-3"}}}},
		},
	})

	assert.Equal(t, "best", match.acoustidID)
	assert.Equal(t, []string{"rec-1", "rec-other"}, match.recordingIDs)
	assert.Equal(t, []string{"rel-1", "rel-2", "rel-3"}, match.releaseIDs)
}

func TestApplyChromaLookupResultThreshold(t *testing.T) {
	t.Parallel()

	var match chromaMatch
	applyChromaLookupResult(&match, []acoustid.LookupResult{{ID: "low", Score: 0.49}})
	assert.Empty(t, match.acoustidID)
	assert.Nil(t, match.recordingIDs)
	assert.Nil(t, match.releaseIDs)
}

func TestConsensusReleaseIDs(t *testing.T) {
	t.Parallel()

	matches := []chromaMatch{
		{releaseIDs: []string{"rel-a", "rel-b"}},
		{releaseIDs: []string{"rel-a"}},
		{releaseIDs: []string{"rel-a", "rel-c"}},
		{releaseIDs: []string{"rel-b", "rel-c"}},
		{releaseIDs: []string{"rel-a", "rel-b"}},
	}
	// rel-a is in 4/5 tracks (>60%), rel-b in 3/5 (exactly 60%, not kept),
	// rel-c in 2/5.
	assert.Equal(t, []string{"rel-a"}, consensusReleaseIDs(matches, 0.6, 5))

	many := make([]chromaMatch, 7)
	for i := range many {
		many[i].releaseIDs = append(many[i].releaseIDs, []string{"r1", "r2", "r3", "r4", "r5", "r6"}...)
	}
	assert.Equal(t, []string{"r1", "r2", "r3", "r4", "r5"}, consensusReleaseIDs(many, 0.6, 5))
}

func TestAttachTrackRecordingIDsIncludesPinnedCandidate(t *testing.T) {
	t.Parallel()

	pinned := &musicbrainz.Release{ID: "pinned"}
	candidates := []releaseCandidate{{release: pinned}}
	matches := []chromaMatch{
		{recordingIDs: []string{"rec-1"}},
		{recordingIDs: []string{"rec-2"}},
	}
	attachTrackRecordingIDs(candidates, matches)

	require.Len(t, candidates, 1)
	assert.Same(t, pinned, candidates[0].release)
	assert.Equal(t, [][]string{{"rec-1"}, {"rec-2"}}, candidates[0].trackRecordingIDs)
}

func TestMergeCandidates(t *testing.T) {
	t.Parallel()

	first := &musicbrainz.Release{ID: "rel-a"}
	second := &musicbrainz.Release{ID: "rel-a"}
	third := &musicbrainz.Release{ID: "rel-b"}

	merged := mergeCandidates([]releaseCandidate{
		{release: first},
		{release: nil},
		{release: second, trackRecordingIDs: [][]string{{"rec-1"}, {"rec-2"}}},
		{release: first, trackRecordingIDs: [][]string{{"rec-1", "rec-3"}}},
		{release: third},
	})
	require.Len(t, merged, 2)
	assert.Same(t, first, merged[0].release)
	assert.Equal(t, [][]string{{"rec-1", "rec-3"}, {"rec-2"}}, merged[0].trackRecordingIDs)
	assert.Same(t, third, merged[1].release)
}

func TestDiffReleaseRecordingIDWeight(t *testing.T) {
	t.Parallel()

	makeRelease := func(recordingID string) *musicbrainz.Release {
		return makeReleaseWithRecordings(recordingID)
	}
	tagFiles := []map[string][]string{{
		normtag.Album:       {"Album"},
		normtag.AlbumArtist: {"Artist"},
		normtag.Artist:      {"Artist"},
		normtag.Title:       {"Song"},
	}}
	trackRecordingIDs := [][]string{{"rec-match"}}

	matching := makeRelease("rec-match")
	matchingScore := diffReleaseScore(matching, tagFiles, trackRecordingIDs)
	assert.InDelta(t, 100, matchingScore, 0)

	other := makeRelease("rec-other")
	otherScore := diffReleaseScore(other, tagFiles, trackRecordingIDs)
	assert.InDelta(t, 100.0/(1+chromaRecordingIDWeight), otherScore, 0)
	assert.Less(t, otherScore, matchingScore)
}

func TestDiffReleaseRecordingIDWeightOrderIndependent(t *testing.T) {
	t.Parallel()

	tagFiles := []map[string][]string{
		{
			normtag.Album:       {"Album"},
			normtag.AlbumArtist: {"Artist"},
			normtag.Artist:      {"Artist"},
			normtag.Title:       {"Song"},
		},
		{
			normtag.Album:       {"Album"},
			normtag.AlbumArtist: {"Artist"},
			normtag.Artist:      {"Artist"},
			normtag.Title:       {"Song"},
		},
	}
	trackRecordingIDs := [][]string{{"rec-1"}, {"rec-2"}}

	// The candidate's tracks are reordered and include an extra bonus track at
	// the front. Positional matching would miss both local tracks.
	candidate := makeReleaseWithRecordings("rec-bonus", "rec-2", "rec-1")
	assert.InDelta(t, 100, diffReleaseScore(candidate, tagFiles, trackRecordingIDs), 0)

	// A candidate with only one of the two recordings gets a partial boost.
	partial := makeReleaseWithRecordings("rec-1", "rec-other")
	partialScore := diffReleaseScore(partial, tagFiles, trackRecordingIDs)
	baseScore := diffReleaseScore(partial, tagFiles, nil)
	expectedPartial := (baseScore + 50*chromaRecordingIDWeight) / (1 + chromaRecordingIDWeight)
	assert.InDelta(t, expectedPartial, partialScore, 0)

	// A release without recording IDs falls back to the tag score instead of
	// being boosted or penalised by the fingerprint heuristic.
	noIDs := makeReleaseWithRecordings("", "")
	assert.InDelta(t, 100, diffReleaseScore(noIDs, tagFiles, trackRecordingIDs), 0)
}

func makeReleaseWithRecordings(recordingIDs ...string) *musicbrainz.Release {
	release := &musicbrainz.Release{
		Title: "Album",
		Artists: []musicbrainz.ArtistCredit{{
			Name:   "Artist",
			Artist: musicbrainz.Artist{Name: "Artist"},
		}},
	}
	media := musicbrainz.Media{Position: 1, TrackCount: len(recordingIDs), Format: "Digital Media"}
	for i, recordingID := range recordingIDs {
		track := musicbrainz.Track{
			ID:       "track-" + strconv.Itoa(i),
			Position: i + 1,
			Title:    "Song",
			Artists: []musicbrainz.ArtistCredit{{
				Name:   "Artist",
				Artist: musicbrainz.Artist{Name: "Artist"},
			}},
		}
		track.Recording.ID = recordingID
		media.Tracks = append(media.Tracks, track)
	}
	release.Media = []musicbrainz.Media{media}
	return release
}

func diffReleaseScore(release *musicbrainz.Release, tagFiles []map[string][]string, trackRecordingIDs [][]string) float64 {
	tracks := releaseTracks(release.Media)
	score, _ := diffRelease(nil, release, mapFunc(tracks, func(_ int, tm releaseTrack) musicbrainz.Track { return tm.track }), tagFiles, trackRecordingIDs)
	return score
}

func TestSelectReleaseCandidatePrefersTrackCountMatch(t *testing.T) {
	t.Parallel()

	pathTags := []PathTags{
		{Path: "/music/1.flac", Tags: map[string][]string{}},
		{Path: "/music/2.flac", Tags: map[string][]string{}},
		{Path: "/music/3.flac", Tags: map[string][]string{}},
	}
	trackRecordingIDs := [][]string{{"rec-1"}, {"rec-2"}, {"rec-3"}}

	mismatched := makeReleaseWithRecordings("rec-1", "rec-2", "rec-3", "rec-4", "rec-5")
	mismatched.ID = "mismatched"
	compatible := makeReleaseWithRecordings("rec-1", "rec-2", "rec-other")
	compatible.ID = "compatible"

	release, tracks, _, _ := selectReleaseCandidate(nil, []releaseCandidate{
		{release: mismatched, trackRecordingIDs: trackRecordingIDs},
		{release: compatible, trackRecordingIDs: trackRecordingIDs},
	}, pathTags)
	require.NotNil(t, release)
	assert.Equal(t, "compatible", release.ID)
	assert.Len(t, tracks, len(pathTags))
}
