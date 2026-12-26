package pathformat_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/partialdate"
	"go.senan.xyz/wrtag/pathformat"
)

func TestValidation(t *testing.T) {
	t.Parallel()

	var pf pathformat.Format
	_, err := pf.Execute(musicbrainz.Release{}, musicbrainz.Media{}, musicbrainz.Track{}, "")
	require.Error(t, err) // we didn't initialise with Parse() yet

	// bad/ambiguous format
	require.ErrorIs(t, pf.Parse(""), pathformat.ErrInvalidFormat)
	require.ErrorIs(t, pf.Parse(" "), pathformat.ErrInvalidFormat)
	require.ErrorIs(t, pf.Parse("🤤"), pathformat.ErrInvalidFormat)

	require.ErrorIs(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " }}/{{ .Release.Title }}`), pathformat.ErrAmbiguousFormat)
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ .Track.Title }}`), pathformat.ErrAmbiguousFormat)
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ .Track.Position }}`), pathformat.ErrAmbiguousFormat)

	// bad data
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " }}/{{ .Release.ID }}/`), pathformat.ErrBadData) // trailing slash
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " }}//`), pathformat.ErrBadData)                  // double slash anyway
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ .Track.ID }}/`), pathformat.ErrBadData)                                             // trailing slash

	// missing safepath
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " }}/{{ .Release.Title }}/{{ .Track.Position }}`), pathformat.ErrInvalidFormat)
	require.ErrorIs(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " }}/{{ .Release.Title }}/{{ .Track.ID }}`), pathformat.ErrInvalidFormat) // Release.Title not safepath'd

	// good
	require.NoError(t, pf.Parse(`/albums/test/{{ artists .Release.Artists | join " " | safepath }}/{{ .Release.Title | safepath }}/{{ .Track.Position }}`))
	assert.Equal(t, "/albums/test", pf.Root())

	// good - MBID-based paths
	require.NoError(t, pf.Parse(`/albums/test/{{ .Release.ID }}/{{ .Track.Recording.ID }}{{ .Ext }}`))
	require.NoError(t, pf.Parse(`/albums/test/{{ .Release.ID }}/{{ .Track.ID }}{{ .Ext }}`))
}

func TestPathFormat(t *testing.T) {
	t.Parallel()

	track := musicbrainz.Track{
		Title:    "Sharon's Tone",
		Position: 1,
	}
	release := musicbrainz.Release{
		Title: "Valvable",
		ReleaseGroup: musicbrainz.ReleaseGroup{
			FirstReleaseDate: musicbrainz.AnyDate{Date: partialdate.Date{Time: time.Date(2019, time.January, 0, 0, 0, 0, 0, time.UTC)}},
		},
		Artists: []musicbrainz.ArtistCredit{
			{
				Name: "credit name",
				Artist: musicbrainz.Artist{
					Name: "Luke Vibert",
				},
			},
		},
		Media: []musicbrainz.Media{{
			Tracks: []musicbrainz.Track{
				track,
			},
			TrackCount: 1,
		}},
	}

	var pf pathformat.Format
	require.NoError(t, pf.Parse(`/music/albums/{{ artists .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ .Release.Title | safepath }}{{ with disambiguation .Release }} ({{ . | safepath }}){{ end }}/{{ pad0 2 .Track.Position }}.{{ .Media.TrackCount | pad0 2 }} {{ .Track.Title | safepath }}{{ .Ext }}`))

	path, err := pf.Execute(release, release.Media[0], release.Media[0].Tracks[0], ".flac")
	require.NoError(t, err)
	assert.Equal(t, `/music/albums/Luke Vibert/(2018) Valvable/01.01 Sharon's Tone.flac`, path)

	release.ReleaseGroup.Disambiguation = "Deluxe Edition"

	path, err = pf.Execute(release, release.Media[0], release.Media[0].Tracks[0], ".flac")
	require.NoError(t, err)
	assert.Equal(t, `/music/albums/Luke Vibert/(2018) Valvable (Deluxe Edition)/01.01 Sharon's Tone.flac`, path)

	require.NoError(t, pf.Parse(`/music/albums/{{ artists .Release.Artists | the | sort | join "; " | safepath }}/{{ .Release.Title | safepath }}/{{ .Track.Position }}{{ .Ext }}`))

	release.Artists[0].Artist.Name = "A House"

	path, err = pf.Execute(release, release.Media[0], release.Media[0].Tracks[0], ".flac")
	require.NoError(t, err)
	assert.Equal(t, `/music/albums/House, A/Valvable/1.flac`, path)

	release.Artists[0].Artist.Name = "The House"

	path, err = pf.Execute(release, release.Media[0], release.Media[0].Tracks[0], ".flac")
	require.NoError(t, err)
	assert.Equal(t, `/music/albums/House, The/Valvable/1.flac`, path)
}

// the .ReleaseDisambiguation and .IsCompilation fields became the disambiguation and
// isCompilation funcs, but stay available on the template data so old formats keep working.
func TestLegacyFields(t *testing.T) {
	t.Parallel()

	const variousArtistsMBID = "89ad4ac3-39f7-470e-963a-56509c546377"

	track := musicbrainz.Track{Title: "Track", Position: 1}
	release := musicbrainz.Release{
		Title: "Album",
		ReleaseGroup: musicbrainz.ReleaseGroup{
			Disambiguation: "remaster",
			Artists:        []musicbrainz.ArtistCredit{{Artist: musicbrainz.Artist{ID: variousArtistsMBID}}},
		},
		Disambiguation: "deluxe",
		Media:          []musicbrainz.Media{{Tracks: []musicbrainz.Track{track}, TrackCount: 1}},
	}

	var pf pathformat.Format
	require.NoError(t, pf.Parse(`/m/{{ .Release.Title | safepath }}{{ if not (eq .ReleaseDisambiguation "") }} ({{ .ReleaseDisambiguation | safepath }}){{ end }}/{{ pad0 2 .Track.Position }}{{ if .IsCompilation }} VA{{ end }}{{ .Ext }}`))

	path, err := pf.Execute(release, release.Media[0], release.Media[0].Tracks[0], ".flac")
	require.NoError(t, err)
	assert.Equal(t, `/m/Album (remaster, deluxe)/01 VA.flac`, path)
}
