package checks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
	"go.senan.xyz/wrtag/tags/normtag"
)

func TestTagsCheck(t *testing.T) {
	t.Parallel()

	completeTags := map[string][]string{
		normtag.MusicBrainzReleaseID:   {"release-id"},
		normtag.MusicBrainzRecordingID: {"track-id"},
		normtag.Title:                  {"Title"},
		normtag.Artist:                 {"Artist"},
		normtag.TrackNumber:            {"1"},
		normtag.Genre:                  {"Electronic"},
		"TIT2":                         {"Alternate title"},
	}
	unknownTags := map[string][]string{
		normtag.MusicBrainzReleaseID:   {"release-id"},
		normtag.MusicBrainzRecordingID: {"track-id"},
		normtag.Title:                  {"Title"},
		normtag.Artist:                 {"Artist"},
		normtag.TrackNumber:            {"1"},
		"CUSTOM_TAG":                   {"x"},
		"EMPTY_CUSTOM":                 {},
	}

	check := checks.NewTagsCheck(nil, nil)
	assert.Equal(t, "tags", check.Name())

	findings, err := check.Check(context.Background(), checks.Subject{
		Tracks: []checks.Track{
			{Path: "/music/complete.flac", Tags: completeTags},
			{Path: "/music/unknown.flac", Tags: unknownTags},
		},
	})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, checks.Finding{
		Check:    "tags",
		Severity: checks.SeverityWarning,
		Path:     "/music/unknown.flac",
		Message:  "unrecognised tag CUSTOM_TAG",
		Data:     map[string]any{"tag": "CUSTOM_TAG"},
	}, findings[0])

	missingTags := map[string][]string{
		normtag.MusicBrainzReleaseID: {"release-id"},
		normtag.Genre:                {"Electronic"},
	}
	findings, err = check.Check(context.Background(), checks.Subject{
		Tracks: []checks.Track{{Path: "/music/missing.flac", Tags: missingTags}},
	})
	require.NoError(t, err)
	require.Len(t, findings, 4)
	var messages []string
	for _, f := range findings {
		assert.Equal(t, checks.SeverityError, f.Severity)
		assert.Equal(t, "/music/missing.flac", f.Path)
		messages = append(messages, f.Message)
	}
	assert.Equal(t, []string{
		"missing required tag MUSICBRAINZ_TRACKID",
		"missing required tag TITLE",
		"missing required tag ARTIST",
		"missing required tag TRACKNUMBER",
	}, messages)

	kept := checks.NewTagsCheck([]string{"custom_tag"}, nil)
	findings, err = kept.Check(context.Background(), checks.Subject{
		Tracks: []checks.Track{{Path: "/music/unknown.flac", Tags: unknownTags}},
	})
	require.NoError(t, err)
	assert.Empty(t, findings)

	ignored := checks.NewTagsCheck(nil, []string{"CUSTOM_TAG"})
	findings, err = ignored.Check(context.Background(), checks.Subject{
		Tracks: []checks.Track{{Path: "/music/unknown.flac", Tags: unknownTags}},
	})
	require.NoError(t, err)
	assert.Empty(t, findings)
}
