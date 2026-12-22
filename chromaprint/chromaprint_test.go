package chromaprint

import (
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
			name:    "bad duration",
			out:     "DURATION=abc\nFINGERPRINT=AQADtExample\n",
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
