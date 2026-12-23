package musicbrainz

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReleaseTracksOrderAndFilters(t *testing.T) {
	t.Parallel()

	var videoTrack Track
	videoTrack.ID = "d1video"
	videoTrack.Position = 3
	videoTrack.Title = "Video"
	videoTrack.Recording.Video = true

	media := []Media{
		{
			Position: 2,
			Format:   "CD",
			Tracks: []Track{
				{ID: "d2t2", Position: 2, Title: "D2 T2"},
				{ID: "d2t1", Position: 1, Title: "D2 T1"},
			},
		},
		{
			Position: 1,
			Format:   "CD",
			Tracks: []Track{
				{ID: "d1t2", Position: 2, Title: "D1 T2"},
				{ID: "d1t1", Position: 1, Title: "D1 T1"},
				videoTrack,
			},
		},
		{Position: 3, Format: "DVD", Tracks: []Track{{ID: "dvd", Position: 1, Title: "DVD"}}},
	}

	got := ReleaseTracks(media)
	var ids []string
	for _, rt := range got {
		ids = append(ids, rt.Track.ID)
	}
	assert.Equal(t, []string{"d1t1", "d1t2", "d2t1", "d2t2"}, ids)

	// input order is not mutated
	assert.Equal(t, "d2t2", media[0].Tracks[0].ID)
	assert.Equal(t, "d1t2", media[1].Tracks[0].ID)
}
