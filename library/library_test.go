package library_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/library"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

func TestListFilesDepth(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755))
	for _, name := range []string{
		"01.flac",
		"cover.jpg",
		"sub/02.flac",
		"sub/deep/03.flac",
	} {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	}

	files, err := library.ListFiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(dir, "01.flac"),
		filepath.Join(dir, "cover.jpg"),
		filepath.Join(dir, "sub", "02.flac"),
	}, files)
}

func TestDirs(t *testing.T) {
	t.Parallel()

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	writeTrack := func(path, mbid, title string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, flac, 0o644))
		if mbid == "" && title == "" {
			return
		}
		require.NoError(t, tags.WriteTags(path, map[string][]string{
			normtag.MusicBrainzReleaseID: {mbid},
			normtag.Album:                {"Album"},
			normtag.AlbumArtist:          {"Artist"},
			normtag.Title:                {title},
		}, tags.Clear))
	}

	root := t.TempDir()
	releaseDir := filepath.Join(root, "Artist", "Album")
	writeTrack(filepath.Join(releaseDir, "disc1", "01 One.flac"), "mbid-multi", "One")
	writeTrack(filepath.Join(releaseDir, "disc2", "01 Two.flac"), "mbid-multi", "Two")
	require.NoError(t, os.WriteFile(filepath.Join(releaseDir, "cover.jpg"), []byte("cover"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(releaseDir, "scans"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(releaseDir, "scans", "scan.jpg"), []byte("scan"), 0o644))

	artistDir := filepath.Join(root, "Other Artist")
	writeTrack(filepath.Join(artistDir, "Album A", "01 A.flac"), "mbid-a", "A")
	writeTrack(filepath.Join(artistDir, "Album B", "01 B.flac"), "mbid-b", "B")

	// untagged multi-disc release falls back to disc directory names
	untaggedDir := filepath.Join(root, "Untagged", "Release")
	writeTrack(filepath.Join(untaggedDir, "disc1", "01.flac"), "", "")
	writeTrack(filepath.Join(untaggedDir, "disc2", "01.flac"), "", "")

	// single audio directory with an origin file is a release
	originDir := filepath.Join(root, "Origin", "Release")
	writeTrack(filepath.Join(originDir, "CD1", "01.flac"), "", "")
	require.NoError(t, os.WriteFile(filepath.Join(originDir, "origin.yaml"), []byte("Artist: x\nName: y\n"), 0o644))

	// a standalone non-audio leaf is still a subject so orphan files can be found
	notesDir := filepath.Join(root, "misc")
	require.NoError(t, os.MkdirAll(notesDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(notesDir, "notes.txt"), []byte("notes"), 0o644))

	require.NoError(t, os.MkdirAll(filepath.Join(root, "empty"), 0o755))

	dirs, err := library.Dirs(root, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{
		releaseDir,
		originDir,
		filepath.Join(artistDir, "Album A"),
		filepath.Join(artistDir, "Album B"),
		untaggedDir,
		notesDir,
	}, dirs)

	// linting an explicit disc path checks the whole release
	dirs, err = library.Dirs("", []string{filepath.Join(releaseDir, "disc1")})
	require.NoError(t, err)
	assert.Equal(t, []string{releaseDir}, dirs)
}

func TestScanTolerant(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	goodPath := filepath.Join(dir, "01 Good.flac")
	require.NoError(t, os.WriteFile(goodPath, flac, 0o644))
	badPath := filepath.Join(dir, "02 Bad.flac")
	require.NoError(t, os.WriteFile(badPath, []byte("not a flac"), 0o644))

	release, err := library.Scan(dir)
	require.NoError(t, err)
	require.Len(t, release.Tracks, 1)
	assert.Equal(t, goodPath, release.Tracks[0].Path)
	require.Len(t, release.Errors, 1)
	assert.Contains(t, release.Errors[0].Error(), badPath)
}
