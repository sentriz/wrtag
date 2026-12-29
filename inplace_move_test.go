package wrtag

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

const (
	inPlaceTestMBID        = "e47d04a4-7460-427d-a731-cc82386d85f1"
	inPlaceTestPathFormat  = "albums/{{ .Release.Title | safepath }}/{{ .Track.Position }}{{ .Ext }}"
	inPlaceTestKatModaName = "Kat Moda"
)

type noopFileSystemOperation struct{}

func (noopFileSystemOperation) CanModifyDest() bool { return true }
func (noopFileSystemOperation) ProcessPath(context.Context, DirContext, string, string, os.FileMode) error {
	return nil
}
func (noopFileSystemOperation) PostSource(context.Context, DirContext, string, string) error {
	return nil
}

func TestUniqueMoveTempPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first, err := uniqueMoveTempPath(dir)
	require.NoError(t, err)
	assert.Equal(t, dir, filepath.Dir(first))
	assert.True(t, strings.HasPrefix(filepath.Base(first), ".wrtag-move-"))

	require.NoError(t, os.WriteFile(first, []byte("x"), 0o644))
	second, err := uniqueMoveTempPath(dir)
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
	_, err = os.Lstat(second)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestIsRealMove(t *testing.T) {
	t.Parallel()

	var nilMove *Move
	for _, tc := range []struct {
		name string
		op   FileSystemOperation
		want bool
	}{
		{name: "move", op: NewMove(false), want: true},
		{name: "move dry run", op: NewMove(true), want: false},
		{name: "move pointer", op: &Move{dryRun: false}, want: true},
		{name: "move pointer dry run", op: &Move{dryRun: true}, want: false},
		{name: "nil move pointer", op: nilMove, want: false},
		{name: "copy", op: NewCopy(false), want: false},
		{name: "reflink", op: NewReflink(false), want: false},
		{name: "custom", op: noopFileSystemOperation{}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, isRealMove(tc.op))
		})
	}
}

func TestLockPathRoots(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "music")
	child := filepath.Join(root, "disc 1")
	sibling := filepath.Join(root, "disc 2")

	assert.Equal(t, []string{root}, lockPathRoots([]string{child, root}))
	assert.Equal(t, []string{root}, lockPathRoots([]string{child, root, sibling}))
	assert.Equal(t, []string{child, sibling}, lockPathRoots([]string{child, sibling, child}))
}

func TestStageCollidingMovesCaseInsensitive(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	upper1 := filepath.Join(dir, "1.FLAC")
	upper2 := filepath.Join(dir, "2.FLAC")
	require.NoError(t, os.WriteFile(upper1, []byte("one"), 0o644))
	require.NoError(t, os.WriteFile(upper2, []byte("two"), 0o644))

	pathTags := []PathTags{{Path: upper1}, {Path: upper2}}
	destPaths := []string{
		filepath.Join(dir, "1.flac"),
		filepath.Join(dir, "2.flac"),
	}

	sources, cleanup, err := stageCollidingMoves(context.Background(), NewMove(false), NewDirContext(), pathTags, destPaths, 0o644)
	require.NoError(t, err)
	require.NotNil(t, cleanup)
	require.Len(t, sources, 2)
	for i, source := range sources {
		assert.NotEqual(t, pathTags[i].Path, source)
		assert.True(t, strings.HasPrefix(filepath.Base(source), ".wrtag-move-"))
		_, err := os.Lstat(source)
		require.NoError(t, err)
		_, err = os.Lstat(pathTags[i].Path)
		require.ErrorIs(t, err, os.ErrNotExist)
	}

	cleanup()
	for i, source := range sources {
		_, err := os.Lstat(source)
		require.ErrorIs(t, err, os.ErrNotExist)
		data, err := os.ReadFile(pathTags[i].Path)
		require.NoError(t, err)
		if i == 0 {
			assert.Equal(t, "one", string(data))
		} else {
			assert.Equal(t, "two", string(data))
		}
	}
}

type stagingRenameFailOp struct {
	failSource string
}

func (stagingRenameFailOp) CanModifyDest() bool { return true }
func (stagingRenameFailOp) PostSource(context.Context, DirContext, string, string) error {
	return nil
}
func (o stagingRenameFailOp) ProcessPath(_ context.Context, _ DirContext, src, dest string, _ os.FileMode) error {
	if !strings.HasPrefix(filepath.Base(dest), ".wrtag-move-") {
		return errors.New("unexpected process path")
	}
	if err := os.Rename(src, dest); err != nil {
		return err
	}
	if filepath.Base(src) == o.failSource {
		return errors.New("chmod failed after rename")
	}
	return nil
}

func TestStageCollidingMovesRestoresWhenProcessPathFailsAfterRename(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := filepath.Join(dir, "a.flac")
	b := filepath.Join(dir, "b.flac")
	require.NoError(t, os.WriteFile(a, []byte("payload-a"), 0o644))
	require.NoError(t, os.WriteFile(b, []byte("payload-b"), 0o644))

	pathTags := []PathTags{{Path: a}, {Path: b}}
	destPaths := []string{b, a}
	op := stagingRenameFailOp{failSource: "b.flac"}

	_, _, err := stageCollidingMoves(context.Background(), op, NewDirContext(), pathTags, destPaths, 0o644)
	require.ErrorContains(t, err, "chmod failed after rename")

	for path, want := range map[string]string{a: "payload-a", b: "payload-b"} {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, want, string(data))
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2)
}

func TestStageCollidingMovesCleanup(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		occupy bool
	}{
		{name: "restores free originals", occupy: false},
		{name: "strands temp when original is occupied", occupy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			a := filepath.Join(dir, "a.flac")
			b := filepath.Join(dir, "b.flac")
			require.NoError(t, os.WriteFile(a, []byte("payload-a"), 0o644))
			require.NoError(t, os.WriteFile(b, []byte("payload-b"), 0o644))

			pathTags := []PathTags{{Path: a}, {Path: b}}
			destPaths := []string{b, a}
			sources, cleanup, err := stageCollidingMoves(context.Background(), NewMove(false), NewDirContext(), pathTags, destPaths, 0o644)
			require.NoError(t, err)

			if tc.occupy {
				// Simulate the first processed track moving its staged source to
				// a destination that is still the original path of the second.
				require.NoError(t, os.Rename(sources[0], destPaths[0]))
			}
			cleanup()

			if tc.occupy {
				data, err := os.ReadFile(b)
				require.NoError(t, err)
				assert.Equal(t, "payload-a", string(data))
				_, err = os.Lstat(a)
				require.ErrorIs(t, err, os.ErrNotExist)

				data, err = os.ReadFile(sources[1])
				require.NoError(t, err)
				assert.Equal(t, "payload-b", string(data))
				entries, err := os.ReadDir(dir)
				require.NoError(t, err)
				assert.Len(t, entries, 2)
				return
			}

			for path, want := range map[string]string{a: "payload-a", b: "payload-b"} {
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, want, string(data))
			}
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Len(t, entries, 2)
		})
	}
}

func TestProcessDirInPlaceMoveRestoresStagedFilesOnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("chmod read-only does not prevent root from writing")
	}
	t.Parallel()

	root := t.TempDir()
	cfg := newInPlaceTestConfig(t, root, 0o444)
	srcDir := filepath.Join(root, "albums", inPlaceTestKatModaName)

	writeInPlaceTestFlac(t, filepath.Join(srcDir, "1.flac"), 3, "The Bells (Festival mix)", "payload-source-1")
	writeInPlaceTestFlac(t, filepath.Join(srcDir, "2.flac"), 1, "Alarms", "payload-source-2")
	writeInPlaceTestFlac(t, filepath.Join(srcDir, "3.flac"), 2, "The Bells", "payload-source-3")

	_, err := ProcessDir(context.Background(), cfg, NewMove(false), srcDir, Always, inPlaceTestMBID)
	require.ErrorContains(t, err, "write tag file")

	entries, err := os.ReadDir(srcDir)
	require.NoError(t, err)
	var temps []string
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
		if strings.HasPrefix(entry.Name(), ".wrtag-move-") {
			temps = append(temps, filepath.Join(srcDir, entry.Name()))
		}
	}
	require.Len(t, temps, 1, "names: %v", names)
	assert.Len(t, names, 3, "names: %v", names)

	data, err := os.ReadFile(filepath.Join(srcDir, "1.flac"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "payload-source-2")
	data, err = os.ReadFile(filepath.Join(srcDir, "3.flac"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "payload-source-3")
	data, err = os.ReadFile(temps[0])
	require.NoError(t, err)
	assert.Contains(t, string(data), "payload-source-1")
}

func TestProcessDirRejectsInPlaceCopyAndReflink(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		op   FileSystemOperation
	}{
		{name: "copy", op: NewCopy(false)},
		{name: "copy dry run", op: NewCopy(true)},
		{name: "reflink", op: NewReflink(false)},
		{name: "reflink dry run", op: NewReflink(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			cfg := newInPlaceTestConfig(t, root, 0o644)
			srcDir := filepath.Join(root, "albums", inPlaceTestKatModaName)

			writeInPlaceTestFlac(t, filepath.Join(srcDir, "1.flac"), 3, "The Bells (Festival mix)", "payload-copy-1")
			writeInPlaceTestFlac(t, filepath.Join(srcDir, "2.flac"), 1, "Alarms", "payload-copy-2")
			writeInPlaceTestFlac(t, filepath.Join(srcDir, "3.flac"), 2, "The Bells", "payload-copy-3")

			_, err := ProcessDir(context.Background(), cfg, tc.op, srcDir, Always, inPlaceTestMBID)
			require.ErrorIs(t, err, ErrCopyOverlapsSource)

			for name, marker := range map[string]string{
				"1.flac": "payload-copy-1",
				"2.flac": "payload-copy-2",
				"3.flac": "payload-copy-3",
			} {
				data, err := os.ReadFile(filepath.Join(srcDir, name))
				require.NoError(t, err)
				assert.Contains(t, string(data), marker)
			}
			entries, err := os.ReadDir(srcDir)
			require.NoError(t, err)
			assert.Len(t, entries, 3)
		})
	}
}

func TestProcessDirRejectsInPlaceCopySelf(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cfg := newInPlaceTestConfig(t, root, 0o644)
	srcDir := filepath.Join(root, "albums", inPlaceTestKatModaName)

	writeInPlaceTestFlac(t, filepath.Join(srcDir, "1.flac"), 1, "Alarms", "payload-self-1")
	writeInPlaceTestFlac(t, filepath.Join(srcDir, "2.flac"), 2, "The Bells", "payload-self-2")
	writeInPlaceTestFlac(t, filepath.Join(srcDir, "3.flac"), 3, "The Bells (Festival mix)", "payload-self-3")

	_, err := ProcessDir(context.Background(), cfg, NewCopy(false), srcDir, Always, inPlaceTestMBID)
	require.ErrorIs(t, err, ErrSelfCopy)
}

type inPlaceProcessPathErrorOp struct {
	err error
}

func (inPlaceProcessPathErrorOp) CanModifyDest() bool { return true }
func (o inPlaceProcessPathErrorOp) ProcessPath(context.Context, DirContext, string, string, os.FileMode) error {
	return o.err
}
func (inPlaceProcessPathErrorOp) PostSource(context.Context, DirContext, string, string) error {
	return nil
}

type inPlaceCorruptingProcessOp struct{}

func (inPlaceCorruptingProcessOp) CanModifyDest() bool { return true }
func (inPlaceCorruptingProcessOp) ProcessPath(_ context.Context, dc DirContext, _, dest string, mode os.FileMode) error {
	dc.knownDestPaths[dest] = struct{}{}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, []byte("not an audio file"), mode)
}
func (inPlaceCorruptingProcessOp) PostSource(context.Context, DirContext, string, string) error {
	return nil
}

type inPlaceFailingAddon struct {
	err error
}

func (inPlaceFailingAddon) Check() error { return nil }
func (a inPlaceFailingAddon) ProcessRelease(context.Context, string, []string) error {
	return a.err
}

func TestProcessDirReleasesPathLocksOnError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		setup   func(t *testing.T, root string) (*Config, FileSystemOperation, string)
		wantErr string
	}{
		{
			name: "process path error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				t.Helper()
				srcDir := filepath.Join(root, "source")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "01.flac"), 1, "Alarms", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "02.flac"), 2, "The Bells", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "03.flac"), 3, "The Bells (Festival mix)", "")
				return newInPlaceTestConfig(t, root, 0o644), inPlaceProcessPathErrorOp{err: errors.New("process boom")}, srcDir
			},
			wantErr: "process boom",
		},
		{
			name: "tag write error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				t.Helper()
				srcDir := filepath.Join(root, "source")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "01.flac"), 1, "Alarms", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "02.flac"), 2, "The Bells", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "03.flac"), 3, "The Bells (Festival mix)", "")
				return newInPlaceTestConfig(t, root, 0o644), inPlaceCorruptingProcessOp{}, srcDir
			},
			wantErr: "write tag file",
		},
		{
			name: "addon error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				t.Helper()
				srcDir := filepath.Join(root, "source")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "01.flac"), 1, "Alarms", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "02.flac"), 2, "The Bells", "")
				writeInPlaceTestFlac(t, filepath.Join(srcDir, "03.flac"), 3, "The Bells (Festival mix)", "")
				cfg := newInPlaceTestConfig(t, root, 0o644, inPlaceFailingAddon{err: errors.New("addon boom")})
				return cfg, NewCopy(false), srcDir
			},
			wantErr: "addon boom",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			cfg, op, srcDir := tc.setup(t, root)

			_, err := ProcessDir(context.Background(), cfg, op, srcDir, Always, inPlaceTestMBID)
			require.ErrorContains(t, err, tc.wantErr)

			done := make(chan error, 1)
			go func() {
				_, err := ProcessDir(context.Background(), cfg, op, srcDir, Always, inPlaceTestMBID)
				done <- err
			}()
			select {
			case retryErr := <-done:
				require.Error(t, retryErr)
			case <-time.After(5 * time.Second):
				t.Fatal("second ProcessDir blocked on a leaked path lock")
			}
		})
	}
}

func newInPlaceTestConfig(t *testing.T, root string, fileMode os.FileMode, addons ...addon.Addon) *Config {
	t.Helper()

	transport := &http.Transport{}
	transport.RegisterProtocol("file", http.NewFileTransportFS(os.DirFS("cmd/wrtag/testdata/responses")))
	httpClient := &http.Client{Transport: transport}

	var pf pathformat.Format
	require.NoError(t, pf.Parse(filepath.Join(root, inPlaceTestPathFormat)))

	return &Config{
		MusicBrainzClient: musicbrainz.MBClient{
			BaseURL:    "file:///musicbrainz/ws/2",
			HTTPClient: httpClient,
			Limiter:    rate.NewLimiter(rate.Inf, 0),
		},
		CoverArtArchiveClient: musicbrainz.CAAClient{
			BaseURL:    "file:///coverartarchive",
			HTTPClient: httpClient,
			Limiter:    rate.NewLimiter(rate.Inf, 0),
		},
		PathFormat:   pf,
		KeepFiles:    map[string]struct{}{},
		Addons:       addons,
		CoverUpgrade: CoverUpgradeNever,
		FileMode:     fileMode,
	}
}

func writeInPlaceTestFlac(t *testing.T, path string, trackNum int, title, payload string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	data, err := os.ReadFile("cmd/wrtag/testdata/empty.flac")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o644))

	tg := map[string][]string{}
	normtag.Set(tg, normtag.Title, title)
	normtag.Set(tg, normtag.Album, inPlaceTestKatModaName)
	normtag.Set(tg, normtag.TrackNumber, strconv.Itoa(trackNum))
	normtag.Set(tg, normtag.MusicBrainzReleaseID, inPlaceTestMBID)
	require.NoError(t, tags.WriteTags(path, tg, tags.Clear))

	if payload != "" {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		require.NoError(t, err)
		_, err = f.WriteString(payload)
		require.NoError(t, err)
		require.NoError(t, f.Close())
	}
}
