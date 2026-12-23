package musicbrainz

import (
	"cmp"
	"slices"
	"strings"
)

// ReleaseTrack is a release track paired with the media it belongs to.
type ReleaseTrack struct {
	Track Track
	Media Media
}

// ReleaseTracks returns the tracks of a release in playback order, skipping
// unsupported media, video tracks, pregaps, and data tracks.
func ReleaseTracks(media []Media) []ReleaseTrack {
	media = slices.Clone(media)
	slices.SortStableFunc(media, func(a, b Media) int {
		return cmp.Compare(a.Position, b.Position)
	})

	var numTracks int
	for _, media := range media {
		numTracks += len(media.Tracks)
		if media.Pregap != nil {
			numTracks++
		}
	}

	tracks := make([]ReleaseTrack, 0, numTracks)
	for _, media := range media {
		if strings.Contains(media.Format, "DVD") || strings.Contains(media.Format, "Blu-ray") {
			// not supported for now
			continue
		}
		if media.Pregap != nil {
			tracks = append(tracks, ReleaseTrack{
				Track: *media.Pregap,
				Media: media,
			})
		}
		for _, track := range media.Tracks {
			if track.Recording.Video {
				continue
			}
			if track.Title == "[data track]" {
				continue
			}
			tracks = append(tracks, ReleaseTrack{
				Track: track,
				Media: media,
			})
		}
	}
	return tracks
}
