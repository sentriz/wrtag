package wrtag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/tags/normtag"
)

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

func TestEnrichReleaseTagsOrthogonalFlags(t *testing.T) {
	t.Parallel()

	var pathFormat Config
	require.NoError(t, pathFormat.PathFormat.Parse("/music/{{ .Release.Title | safepath }}/{{ .Track.Position }}{{ .Ext }}"))

	t.Run("from path only", func(t *testing.T) {
		t.Parallel()

		cfg := pathFormat
		cfg.FromPath = true
		pathTags := []PathTags{{
			Path: "/music/The Artist/(2013) Album/01 - Song One.flac",
			Tags: map[string][]string{},
		}}

		require.NoError(t, enrichReleaseTags(pathTags, "/music/The Artist/(2013) Album", &cfg))
		assert.Equal(t, "Album", normtag.Get(pathTags[0].Tags, normtag.Album))
		assert.Equal(t, "The Artist", normtag.Get(pathTags[0].Tags, normtag.AlbumArtist))
		assert.Equal(t, "The Artist", normtag.Get(pathTags[0].Tags, normtag.Artist))
		assert.Equal(t, "2013", normtag.Get(pathTags[0].Tags, normtag.Date))
		assert.Empty(t, normtag.Get(pathTags[0].Tags, normtag.Title))
		assert.Empty(t, normtag.Get(pathTags[0].Tags, normtag.TrackNumber))
	})

	t.Run("propagate tags only", func(t *testing.T) {
		t.Parallel()

		cfg := pathFormat
		cfg.PropagateTags = true
		pathTags := []PathTags{
			{Path: "/music/plain/01 - Song One.flac", Tags: map[string][]string{}},
			{Path: "/music/plain/02 - Song Two.flac", Tags: map[string][]string{}},
		}
		normtag.Set(pathTags[0].Tags, normtag.Album, "Album")
		normtag.Set(pathTags[0].Tags, normtag.AlbumArtist, "The Artist")

		require.NoError(t, enrichReleaseTags(pathTags, "/music/plain", &cfg))
		assert.Equal(t, "Album", normtag.Get(pathTags[1].Tags, normtag.Album))
		assert.Equal(t, "The Artist", normtag.Get(pathTags[1].Tags, normtag.AlbumArtist))
		assert.Equal(t, "The Artist", normtag.Get(pathTags[1].Tags, normtag.Artist))
		assert.Empty(t, normtag.Get(pathTags[1].Tags, normtag.Title))
		assert.Empty(t, normtag.Get(pathTags[1].Tags, normtag.TrackNumber))
	})

	t.Run("from filename enables all passes", func(t *testing.T) {
		t.Parallel()

		cfg := pathFormat
		cfg.FromFilename = true
		pathTags := []PathTags{
			{Path: "/music/The Artist/(2013) Album/02 - Song Two.flac", Tags: map[string][]string{}},
			{Path: "/music/The Artist/(2013) Album/01 - Song One.flac", Tags: map[string][]string{}},
		}
		normtag.Set(pathTags[0].Tags, normtag.Album, "Album")
		normtag.Set(pathTags[0].Tags, normtag.AlbumArtist, "The Artist")

		require.NoError(t, enrichReleaseTags(pathTags, "/music/The Artist/(2013) Album", &cfg))
		assert.Equal(t, "Song One", normtag.Get(pathTags[0].Tags, normtag.Title))
		assert.Equal(t, "1", normtag.Get(pathTags[0].Tags, normtag.TrackNumber))
		assert.Equal(t, "Song Two", normtag.Get(pathTags[1].Tags, normtag.Title))
		assert.Equal(t, "2", normtag.Get(pathTags[1].Tags, normtag.TrackNumber))
	})
}

func TestEnrichReleaseTagsCustomFilenamePatterns(t *testing.T) {
	t.Parallel()

	cfg := Config{
		FromFilename:     true,
		FilenamePatterns: []string{`(?i)^(?P<title>.+?) ~ (?P<artist>.+)$`},
	}
	pathTags := makeRelease("Song One ~ The Artist.flac", "Song Two ~ The Artist.flac")

	require.NoError(t, enrichReleaseTags(pathTags, "/music", &cfg))
	assert.Equal(t, "Song One", normtag.Get(pathTags[0].Tags, normtag.Title))
	assert.Equal(t, "The Artist", normtag.Get(pathTags[0].Tags, normtag.Artist))
	assert.Equal(t, "Song Two", normtag.Get(pathTags[1].Tags, normtag.Title))
	assert.Equal(t, "The Artist", normtag.Get(pathTags[1].Tags, normtag.Artist))

	cfg.FilenamePatterns = []string{`(`}
	require.Error(t, enrichReleaseTags(pathTags, "/music", &cfg))
	cfg.FilenamePatterns = []string{`(?i)^(.+)$`}
	require.Error(t, enrichReleaseTags(pathTags, "/music", &cfg))
}

func TestEnrichReleaseTagsPathAndFilenameOrdering(t *testing.T) {
	t.Parallel()

	var cfg Config
	cfg.FromFilename = true
	require.NoError(t, cfg.PathFormat.Parse("/music/{{ .Release.Title | safepath }}/{{ .Track.Position }}{{ .Ext }}"))

	srcDir := "/music/The Artist/(2013) Album"
	pathTags := []PathTags{
		{Path: srcDir + "/disc 1/02 - Song B.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/disc 1/01 - Song A.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/disc 2/01 - Song C.flac", Tags: map[string][]string{}},
	}
	normtag.Set(pathTags[0].Tags, normtag.TrackNumber, "99")
	normtag.Set(pathTags[1].Tags, normtag.TrackNumber, "98")
	normtag.Set(pathTags[2].Tags, normtag.TrackNumber, "97")

	require.NoError(t, enrichReleaseTags(pathTags, srcDir, &cfg))
	for _, pt := range pathTags {
		assert.Equal(t, "Album", normtag.Get(pt.Tags, normtag.Album))
		assert.Equal(t, "The Artist", normtag.Get(pt.Tags, normtag.AlbumArtist))
		assert.Equal(t, "The Artist", normtag.Get(pt.Tags, normtag.Artist))
		assert.Equal(t, "2013", normtag.Get(pt.Tags, normtag.Date))
	}
	assert.Equal(t, srcDir+"/disc 1/01 - Song A.flac", pathTags[0].Path)
	assert.Equal(t, srcDir+"/disc 1/02 - Song B.flac", pathTags[1].Path)
	assert.Equal(t, srcDir+"/disc 2/01 - Song C.flac", pathTags[2].Path)
	// Existing track-number tags are never overwritten; filename numbers are
	// only used to order tracks before matching.
	assert.Equal(t, "98", normtag.Get(pathTags[0].Tags, normtag.TrackNumber))
	assert.Equal(t, "99", normtag.Get(pathTags[1].Tags, normtag.TrackNumber))
	assert.Equal(t, "97", normtag.Get(pathTags[2].Tags, normtag.TrackNumber))
}

func TestReleaseQueryDatePreservesYearPrecision(t *testing.T) {
	t.Parallel()

	date, dateText := releaseQueryDate("2013")
	assert.Equal(t, "2013", dateText)
	assert.Equal(t, 2013, date.Year())

	date, dateText = releaseQueryDate("2013-05-14")
	assert.Equal(t, "2013-05-14", dateText)
	assert.Equal(t, 2013, date.Year())

	date, dateText = releaseQueryDate("not a date")
	assert.True(t, date.IsZero())
	assert.Empty(t, dateText)
}

func TestEnrichReleaseTagsFlatMultiDiscInferredDiscOrdering(t *testing.T) {
	t.Parallel()

	var cfg Config
	cfg.FromFilename = true

	srcDir := "/music/The Artist/13 CDs"
	pathTags := []PathTags{
		{Path: srcDir + "/01.03 Thirteen.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/01.03 Disc Five.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/02.03 Disc Four Second.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/02.03 Disc One Second.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/01.03 Disc Four First.flac", Tags: map[string][]string{}},
		{Path: srcDir + "/01.03 Disc One First.flac", Tags: map[string][]string{}},
	}
	// Disc 13 and disc 1 carry real DISC tags; the disc 4 and disc 5 files only
	// carry the observed album suffix and must have their disc inferred.
	normtag.Set(pathTags[0].Tags, normtag.Title, "Thirteen")
	normtag.Set(pathTags[0].Tags, normtag.Album, "13 CDs")
	normtag.Set(pathTags[0].Tags, normtag.DiscNumber, "13")
	normtag.Set(pathTags[0].Tags, normtag.TrackNumber, "1")
	normtag.Set(pathTags[1].Tags, normtag.Title, "Disc Five")
	normtag.Set(pathTags[1].Tags, normtag.Album, "13 CDs (disc 5)")
	normtag.Set(pathTags[1].Tags, normtag.TrackNumber, "1")
	normtag.Set(pathTags[2].Tags, normtag.Title, "Disc Four Second")
	normtag.Set(pathTags[2].Tags, normtag.Album, "13 CDs (disc 4)")
	normtag.Set(pathTags[2].Tags, normtag.TrackNumber, "2")
	normtag.Set(pathTags[3].Tags, normtag.Title, "Disc One Second")
	normtag.Set(pathTags[3].Tags, normtag.Album, "13 CDs")
	normtag.Set(pathTags[3].Tags, normtag.DiscNumber, "1")
	normtag.Set(pathTags[3].Tags, normtag.TrackNumber, "32")
	normtag.Set(pathTags[4].Tags, normtag.Title, "Disc Four First")
	normtag.Set(pathTags[4].Tags, normtag.Album, "13 CDs (disc 4)")
	normtag.Set(pathTags[4].Tags, normtag.TrackNumber, "25")
	normtag.Set(pathTags[5].Tags, normtag.Title, "Disc One First")
	normtag.Set(pathTags[5].Tags, normtag.Album, "13 CDs")
	normtag.Set(pathTags[5].Tags, normtag.DiscNumber, "1")
	normtag.Set(pathTags[5].Tags, normtag.TrackNumber, "25")

	require.NoError(t, enrichReleaseTags(pathTags, srcDir, &cfg))

	wantPaths := []string{
		srcDir + "/01.03 Disc One First.flac",
		srcDir + "/02.03 Disc One Second.flac",
		srcDir + "/01.03 Disc Four First.flac",
		srcDir + "/02.03 Disc Four Second.flac",
		srcDir + "/01.03 Disc Five.flac",
		srcDir + "/01.03 Thirteen.flac",
	}
	wantDiscs := []string{"1", "1", "4", "4", "5", "13"}
	for i := range pathTags {
		assert.Equal(t, wantPaths[i], pathTags[i].Path, "track %d path", i)
		assert.Equal(t, wantDiscs[i], normtag.Get(pathTags[i].Tags, normtag.DiscNumber), "track %d disc", i)
	}
	// Existing tags are preserved: stale global track numbers order nothing and
	// the album suffix remains untouched in memory.
	assert.Equal(t, "25", normtag.Get(pathTags[0].Tags, normtag.TrackNumber))
	assert.Equal(t, "32", normtag.Get(pathTags[1].Tags, normtag.TrackNumber))
	assert.Equal(t, "13 CDs (disc 4)", normtag.Get(pathTags[2].Tags, normtag.Album))
	assert.Equal(t, "13 CDs (disc 5)", normtag.Get(pathTags[4].Tags, normtag.Album))
}
