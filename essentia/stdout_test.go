//go:build unix

package essentia

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadIncludesStdoutInError(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	dir := t.TempDir()
	bin := filepath.Join(dir, StreamingExtractorMusicCommand)
	require.NoError(t, os.WriteFile(bin, []byte(`#!/bin/sh
echo "SingleBeatLoudness: size of input beat cannot be smaller than beatWindowSize + beatDuration"
exit 1
`), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := Read(context.Background(), "track.flac")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no JSON found in output")
	assert.Contains(t, err.Error(), "SingleBeatLoudness: size of input beat cannot be smaller than beatWindowSize + beatDuration")
}
