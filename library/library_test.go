package library_test

import (
	"errors"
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

func TestDirsMultiDiscPromotionAndDuplicateAlbums(t *testing.T) {
	t.Parallel()

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	writeTrack := func(path string, tag map[string][]string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, flac, 0o644))
		require.NoError(t, tags.WriteTags(path, tag, tags.Clear))
	}

	root := t.TempDir()

	untagged := filepath.Join(root, "Untagged", "Release")
	writeTrack(filepath.Join(untagged, "disc1", "01.flac"), nil)
	writeTrack(filepath.Join(untagged, "disc2", "01.flac"), nil)

	// sibling album directories sharing an MBID are duplicate copies, not discs
	mbitDup := filepath.Join(root, "MBID Duplicates")
	dupTags := map[string][]string{
		normtag.MusicBrainzReleaseID: {"mbid-dup"},
		normtag.Album:                {"Album"},
		normtag.AlbumArtist:          {"Artist"},
	}
	writeTrack(filepath.Join(mbitDup, "Album A", "01.flac"), dupTags)
	writeTrack(filepath.Join(mbitDup, "Album B", "01.flac"), dupTags)

	// sibling album directories sharing album and artist tags are also separate
	albumDup := filepath.Join(root, "Album Duplicates")
	albumTags := map[string][]string{
		normtag.Album:       {"Album"},
		normtag.AlbumArtist: {"Artist"},
	}
	writeTrack(filepath.Join(albumDup, "Album A", "01.flac"), albumTags)
	writeTrack(filepath.Join(albumDup, "Album B", "01.flac"), albumTags)

	// disc-named directories are sufficient to identify an untagged multi-disc
	// release, and an explicit disc path is promoted to the release.
	dirs, err := library.Dirs("", []string{filepath.Join(untagged, "disc1")})
	require.NoError(t, err)
	assert.Equal(t, []string{untagged}, dirs)

	dirs, err = library.Dirs(root, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(albumDup, "Album A"),
		filepath.Join(albumDup, "Album B"),
		filepath.Join(mbitDup, "Album A"),
		filepath.Join(mbitDup, "Album B"),
		untagged,
	}, dirs)

	// an explicit ordinary album directory is not promoted to its parent just
	// because a sibling has the same release tags
	dirs, err = library.Dirs("", []string{filepath.Join(mbitDup, "Album A")})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(mbitDup, "Album A")}, dirs)

	dirs, err = library.Dirs("", []string{filepath.Join(albumDup, "Album B")})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(albumDup, "Album B")}, dirs)
}

func TestDirsMultiDiscDistinctDiscNumbers(t *testing.T) {
	t.Parallel()

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	writeTrack := func(path string, discNumber string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, flac, 0o644))
		require.NoError(t, tags.WriteTags(path, map[string][]string{
			normtag.MusicBrainzReleaseID: {"mbid-multi"},
			normtag.Album:                {"Album"},
			normtag.AlbumArtist:          {"Artist"},
			normtag.DiscNumber:           {discNumber},
		}, tags.Clear))
	}

	root := t.TempDir()
	releaseDir := filepath.Join(root, "Artist", "Release")
	writeTrack(filepath.Join(releaseDir, "Part A", "01.flac"), "1")
	writeTrack(filepath.Join(releaseDir, "Part B", "01.flac"), "2")

	dirs, err := library.Dirs(root, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{releaseDir}, dirs)

	dirs, err = library.Dirs("", []string{filepath.Join(releaseDir, "Part B")})
	require.NoError(t, err)
	assert.Equal(t, []string{releaseDir}, dirs)
}

func TestDirsSymlinkedAudioFiles(t *testing.T) {
	t.Parallel()

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	storage := t.TempDir()
	realTrack := filepath.Join(storage, "01.flac")
	require.NoError(t, os.WriteFile(realTrack, flac, 0o644))

	root := t.TempDir()
	releaseDir := filepath.Join(root, "Artist", "Release")
	require.NoError(t, os.MkdirAll(releaseDir, 0o755))
	linkTrack := filepath.Join(releaseDir, "01.flac")
	require.NoError(t, os.Symlink(realTrack, linkTrack))

	files, err := library.ListFiles(releaseDir)
	require.NoError(t, err)
	assert.Equal(t, []string{linkTrack}, files)

	dirs, err := library.Dirs(root, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{releaseDir}, dirs)

	release, err := library.Scan(releaseDir)
	require.NoError(t, err)
	require.Len(t, release.Tracks, 1)
	assert.Equal(t, linkTrack, release.Tracks[0].Path)
}

func TestDirsDoesNotFollowSymlinkedChildDirs(t *testing.T) {
	t.Parallel()

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	target := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(target, "01.flac"), flac, 0o644))

	root := t.TempDir()
	releaseDir := filepath.Join(root, "Artist", "Release")
	require.NoError(t, os.MkdirAll(releaseDir, 0o755))
	require.NoError(t, os.Symlink(target, filepath.Join(releaseDir, "disc1")))

	// Symlinked child directories are documented as not traversed.
	dirs, err := library.Dirs(root, nil)
	require.NoError(t, err)
	assert.Empty(t, dirs)
}

func TestWalkDirsStopsOnCallbackError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		dir := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0o644))
	}

	stop := errors.New("stop")
	var visited []string
	err := library.WalkDirs(root, nil, func(dir string) error {
		visited = append(visited, dir)
		if len(visited) == 2 {
			return stop
		}
		return nil
	})
	require.ErrorIs(t, err, stop)
	assert.Equal(t, []string{
		filepath.Join(root, "a"),
		filepath.Join(root, "b"),
	}, visited)

	// deduplicates overlapping targets during streaming
	visited = nil
	err = library.WalkDirs(root, []string{root, filepath.Join(root, "a")}, func(dir string) error {
		visited = append(visited, dir)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(root, "a"),
		filepath.Join(root, "b"),
		filepath.Join(root, "c"),
	}, visited)
}
