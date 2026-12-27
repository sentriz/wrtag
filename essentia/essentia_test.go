//go:build unix

package essentia

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFakeExtractor(t *testing.T, script string) (pidFile, markerFile string) {
	t.Helper()

	dir := t.TempDir()
	bin := filepath.Join(dir, StreamingExtractorMusicCommand)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))

	pidFile = filepath.Join(dir, "pid")
	markerFile = filepath.Join(dir, "marker")
	t.Setenv("ESSENTIA_TEST_PID", pidFile)
	t.Setenv("ESSENTIA_TEST_MARKER", markerFile)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return pidFile, markerFile
}

func requireProcessReaped(t *testing.T, pidFile string) {
	t.Helper()

	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	require.NoError(t, err)

	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("process %d was not reaped (kill returned %v)", pid, err)
	}
}

func TestReadWaitsForSubprocessAndReapsIt(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	pidFile, markerFile := writeFakeExtractor(t, fmt.Sprintf(`#!/bin/sh
echo "analysis progress"
echo '{"rhythm":{"bpm":128.5},"tonal":{"key_key":"C#","key_scale":"minor"}}'
echo $$ > "$ESSENTIA_TEST_PID"
sleep 0.2
echo done > "$ESSENTIA_TEST_MARKER"
`))

	start := time.Now()
	info, err := Read(context.Background(), "track.flac")
	require.NoError(t, err)
	require.NotNil(t, info)

	assert.InDelta(t, 128.5, info.Rhythm.BPM, 0)
	assert.Equal(t, "C#", info.Tonal.KeyKey)
	assert.Equal(t, "minor", info.Tonal.KeyScale)
	assert.FileExists(t, markerFile)
	assert.GreaterOrEqual(t, time.Since(start), 150*time.Millisecond)
	requireProcessReaped(t, pidFile)
}

func TestReadReapsSubprocessOnInvalidOutput(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	pidFile, _ := writeFakeExtractor(t, `#!/bin/sh
echo $$ > "$ESSENTIA_TEST_PID"
echo "not json"
`)

	_, err := Read(context.Background(), "track.flac")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no JSON found in output")
	requireProcessReaped(t, pidFile)
}

func TestReadReapsSubprocessOnDecodeError(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	pidFile, _ := writeFakeExtractor(t, `#!/bin/sh
echo $$ > "$ESSENTIA_TEST_PID"
echo '{not json'
`)

	_, err := Read(context.Background(), "track.flac")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode json")
	requireProcessReaped(t, pidFile)
}

func TestReadDoesNotMaskOriginalErrorWithWaitError(t *testing.T) {
	//nolint:paralleltest // mutates PATH via t.Setenv
	pidFile, _ := writeFakeExtractor(t, `#!/bin/sh
echo $$ > "$ESSENTIA_TEST_PID"
echo "not json"
echo "boom" >&2
exit 1
`)

	_, err := Read(context.Background(), "track.flac")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no JSON found in output")
	assert.Contains(t, err.Error(), "stderr")
	assert.NotContains(t, err.Error(), "wait cmd")
	requireProcessReaped(t, pidFile)
}
