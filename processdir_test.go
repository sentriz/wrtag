package wrtag

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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

const katModaMBID = "e47d04a4-7460-427d-a731-cc82386d85f1"

const processDirTestPathFormat = "albums/{{ .Release.Title | safepath }}/{{ .Track.Position }}{{ .Ext }}"

func newProcessDirTestConfig(t *testing.T, root string, pathFmt string, addons ...addon.Addon) *Config {
	t.Helper()

	transport := &http.Transport{}
	transport.RegisterProtocol("file", http.NewFileTransportFS(os.DirFS("cmd/wrtag/testdata/responses")))
	httpClient := &http.Client{Transport: transport}

	var pf pathformat.Format
	require.NoError(t, pf.Parse(filepath.Join(root, pathFmt)))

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
		FileMode:     0o644,
	}
}

func makeKatModaSource(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))

	data, err := os.ReadFile("cmd/wrtag/testdata/empty.flac")
	require.NoError(t, err)

	titles := []string{"Alarms", "The Bells", "The Bells (Festival mix)"}
	for i, title := range titles {
		path := filepath.Join(dir, strconv.Itoa(i+1)+".flac")
		require.NoError(t, os.WriteFile(path, data, 0o644))

		tg := map[string][]string{}
		normtag.Set(tg, normtag.Title, title)
		normtag.Set(tg, normtag.Artist, "Jeff Mills")
		normtag.Set(tg, normtag.Album, "Kat Moda")
		normtag.Set(tg, normtag.TrackNumber, strconv.Itoa(i+1))
		normtag.Set(tg, normtag.MusicBrainzReleaseID, katModaMBID)
		require.NoError(t, tags.WriteTags(path, tg, tags.Clear))
	}
}

type failingAddon struct {
	err error
}

func (a failingAddon) Check() error { return nil }
func (a failingAddon) ProcessRelease(context.Context, string, []string) error {
	return a.err
}

type funcAddon func(context.Context, string, []string) error

func (f funcAddon) Check() error { return nil }
func (f funcAddon) ProcessRelease(ctx context.Context, cover string, paths []string) error {
	return f(ctx, cover, paths)
}

type processPathErrorOp struct {
	err error
}

func (processPathErrorOp) CanModifyDest() bool { return true }
func (o processPathErrorOp) ProcessPath(context.Context, DirContext, string, string, os.FileMode) error {
	return o.err
}
func (processPathErrorOp) PostSource(context.Context, DirContext, string, string) error {
	return nil
}

type corruptingProcessOp struct{}

func (corruptingProcessOp) CanModifyDest() bool { return true }
func (corruptingProcessOp) ProcessPath(_ context.Context, dc DirContext, _, dest string, mode os.FileMode) error {
	dc.knownDestPaths[dest] = struct{}{}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, []byte("not an audio file"), mode)
}
func (corruptingProcessOp) PostSource(context.Context, DirContext, string, string) error {
	return nil
}

func runProcessDir(ctx context.Context, cfg *Config, op FileSystemOperation, srcDir string) (*SearchResult, error) {
	return ProcessDir(ctx, cfg, op, srcDir, Always, katModaMBID)
}

func TestProcessDirUnlocksPathsOnError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		setup     func(t *testing.T, root string) (*Config, FileSystemOperation, string)
		wantErr   string
		wantErrIs error
	}{
		{
			name: "self copy",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				srcDir := filepath.Join(root, "albums", "Kat Moda")
				makeKatModaSource(t, srcDir)
				return newProcessDirTestConfig(t, root, processDirTestPathFormat), NewCopy(false), srcDir
			},
			wantErrIs: ErrSelfCopy,
		},
		{
			name: "process path error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				srcDir := filepath.Join(root, "source")
				makeKatModaSource(t, srcDir)
				return newProcessDirTestConfig(t, root, processDirTestPathFormat), processPathErrorOp{err: errors.New("process boom")}, srcDir
			},
			wantErr: "process boom",
		},
		{
			name: "tag write error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				srcDir := filepath.Join(root, "source")
				makeKatModaSource(t, srcDir)
				return newProcessDirTestConfig(t, root, processDirTestPathFormat), corruptingProcessOp{}, srcDir
			},
			wantErr: "write tag file",
		},
		{
			name: "addon error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				srcDir := filepath.Join(root, "source")
				makeKatModaSource(t, srcDir)
				cfg := newProcessDirTestConfig(t, root, processDirTestPathFormat, failingAddon{err: errors.New("addon boom")})
				return cfg, NewCopy(false), srcDir
			},
			wantErr: "addon boom",
		},
		{
			name: "trim error",
			setup: func(t *testing.T, root string) (*Config, FileSystemOperation, string) {
				srcDir := filepath.Join(root, "source")
				makeKatModaSource(t, srcDir)
				cfg := newProcessDirTestConfig(t, root, processDirTestPathFormat, funcAddon(func(_ context.Context, _ string, paths []string) error {
					return os.RemoveAll(filepath.Dir(paths[0]))
				}))
				return cfg, NewCopy(false), srcDir
			},
			wantErr: "trim",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cfg, op, srcDir := tc.setup(t, root)

			_, err := runProcessDir(context.Background(), cfg, op, srcDir)
			require.Error(t, err)
			if tc.wantErrIs != nil {
				assert.ErrorIs(t, err, tc.wantErrIs)
			}
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
			}

			// A second run using the same srcDir/destDir hierarchy must not
			// block on any tree lock leaked by the failed first run.
			done := make(chan error, 1)
			go func() {
				_, err := runProcessDir(context.Background(), cfg, op, srcDir)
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

func TestLockPathRoots(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "music")
	child := filepath.Join(root, "disc 1")
	sibling := filepath.Join(root, "disc 2")

	assert.Equal(t, []string{root}, lockPathRoots([]string{child, root}))
	assert.Equal(t, []string{root}, lockPathRoots([]string{child, root, sibling}))
	assert.Equal(t, []string{child, sibling}, lockPathRoots([]string{child, sibling, child}))
	assert.Equal(t, []string{"/"}, lockPathRoots([]string{"/", "/music"}))
}

func TestProcessDirLocksNestedSourceAndDest(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	makeKatModaSource(t, root)
	cfg := newProcessDirTestConfig(t, root, processDirTestPathFormat)

	done := make(chan error, 1)
	go func() {
		_, err := ProcessDir(context.Background(), cfg, NewCopy(false), root, Always, katModaMBID)
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("ProcessDir blocked when destination is inside source directory")
	}
}
