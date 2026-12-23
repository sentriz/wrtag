package checks_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
)

func TestOrphanCheck(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "01 Track.flac"), flac, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("cover"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rip.log"), []byte("log"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rip.cue"), []byte("cue"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.bin"), []byte("stray"), 0o644))

	check := checks.NewOrphanCheck(map[string]struct{}{
		"*.log": {},
		"*.cue": {},
	})
	assert.Equal(t, "orphan", check.Name())

	findings, err := check.Check(context.Background(), checks.Subject{
		Dir: dir,
		Files: []string{
			filepath.Join(dir, "01 Track.flac"),
			filepath.Join(dir, "cover.jpg"),
			filepath.Join(dir, "rip.log"),
			filepath.Join(dir, "rip.cue"),
			filepath.Join(dir, "stray.bin"),
		},
	})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, checks.Finding{
		Check:    "orphan",
		Severity: checks.SeverityWarning,
		Path:     filepath.Join(dir, "stray.bin"),
		Message:  "orphan file",
	}, findings[0])
}

func TestOrphanCheckKeepFileGlob(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "disc1"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kept-1.log"), []byte("log"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "disc1", "nested.log"), []byte("log"), 0o644))

	// keep-file patterns are matched against the release directory with
	// fileutil.GlobDir, so nested files do not match a top-level pattern.
	check := checks.NewOrphanCheck(map[string]struct{}{"*.log": {}})
	findings, err := check.Check(context.Background(), checks.Subject{
		Dir: dir,
		Files: []string{
			filepath.Join(dir, "kept-1.log"),
			filepath.Join(dir, "disc1", "nested.log"),
		},
	})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, filepath.Join(dir, "disc1", "nested.log"), findings[0].Path)
}
