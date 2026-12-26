package chromaprint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOutput(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		out     string
		want    Fingerprint
		wantErr bool
	}{
		{
			name: "valid",
			out:  "DURATION=123\nFINGERPRINT=AQADtExample\n",
			want: Fingerprint{Duration: 123, Fingerprint: "AQADtExample"},
		},
		{
			name: "decimal duration",
			out:  "DURATION=123.9\nFINGERPRINT=AQADtExample\n",
			want: Fingerprint{Duration: 123, Fingerprint: "AQADtExample"},
		},
		{
			name: "extra lines",
			out:  "INFO: warning\nDURATION=45\nFINGERPRINT=AQADtOther\n",
			want: Fingerprint{Duration: 45, Fingerprint: "AQADtOther"},
		},
		{
			name:    "missing duration",
			out:     "FINGERPRINT=AQADtExample\n",
			wantErr: true,
		},
		{
			name:    "missing fingerprint",
			out:     "DURATION=123\n",
			wantErr: true,
		},
		{
			name:    "empty fingerprint",
			out:     "DURATION=123\nFINGERPRINT=\n",
			wantErr: true,
		},
		{
			name:    "bad duration",
			out:     "DURATION=abc\nFINGERPRINT=AQADtExample\n",
			wantErr: true,
		},
		{
			name:    "negative duration",
			out:     "DURATION=-5\nFINGERPRINT=AQADtExample\n",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseOutput(tc.out)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestCalculateMissingFpcalc(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := Calculate(t.Context(), "track.flac")
	require.ErrorIs(t, err, ErrNoFpcalc)
}

func TestCalculate(t *testing.T) {
	dir := t.TempDir()
	fpcalc := filepath.Join(dir, FpcalcCommand)
	require.NoError(t, os.WriteFile(fpcalc, []byte("#!/bin/sh\necho 'DURATION=61.5'\necho 'FINGERPRINT=AQADtTest'\n"), 0o755))
	t.Setenv("PATH", dir)

	got, err := Calculate(t.Context(), "track.flac")
	require.NoError(t, err)
	assert.Equal(t, Fingerprint{Duration: 61, Fingerprint: "AQADtTest"}, got)
}

func TestCalculateFailure(t *testing.T) {
	dir := t.TempDir()
	fpcalc := filepath.Join(dir, FpcalcCommand)
	require.NoError(t, os.WriteFile(fpcalc, []byte("#!/bin/sh\necho 'cannot read file' >&2\nexit 1\n"), 0o755))
	t.Setenv("PATH", dir)

	_, err := Calculate(t.Context(), "track.flac")
	require.ErrorContains(t, err, "run fpcalc")
	require.ErrorContains(t, err, "cannot read file")
}

func TestCalculateEmptyFingerprint(t *testing.T) {
	dir := t.TempDir()
	fpcalc := filepath.Join(dir, FpcalcCommand)
	require.NoError(t, os.WriteFile(fpcalc, []byte("#!/bin/sh\necho 'ERROR: Empty fingerprint' >&2\nexit 2\n"), 0o755))
	t.Setenv("PATH", dir)

	_, err := Calculate(t.Context(), "track.flac")
	require.ErrorIs(t, err, ErrEmptyFingerprint)
	require.ErrorContains(t, err, "Empty fingerprint")
}
