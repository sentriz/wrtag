//go:build unix

package musicdesc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.senan.xyz/wrtag/essentia"
)

func TestProcessReleaseSkipsExtractorFailure(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	dir := t.TempDir()
	bin := filepath.Join(dir, essentia.StreamingExtractorMusicCommand)
	require.NoError(t, os.WriteFile(bin, []byte(`#!/bin/sh
echo "SingleBeatLoudness: size of input beat cannot be smaller than beatWindowSize + beatDuration"
exit 1
`), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	a := MusicDescAddon{force: true}
	err := a.ProcessRelease(context.Background(), "", []string{filepath.Join(dir, "track.flac")})
	require.NoError(t, err)
}

func TestProcessReleaseReturnsContextError(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	dir := t.TempDir()
	bin := filepath.Join(dir, essentia.StreamingExtractorMusicCommand)
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\nsleep 5\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	a := MusicDescAddon{force: true}
	err := a.ProcessRelease(ctx, "", []string{filepath.Join(dir, "track.flac")})
	require.Error(t, err)
}
