package wrtag_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag"
	"go.senan.xyz/wrtag/checks"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/pathformat"
	"golang.org/x/time/rate"
)

const importCheckReleaseID = "e47d04a4-7460-427d-a731-cc82386d85f1"

type testImportCheck struct {
	name      string
	findings  []checks.Finding
	calls     int
	applied   []string
	releaseOK bool
}

func (c *testImportCheck) Name() string { return c.name }

func (c *testImportCheck) Check(_ context.Context, subject checks.Subject) ([]checks.Finding, error) {
	c.calls++
	c.releaseOK = subject.Release != nil
	return c.findings, nil
}

func (c *testImportCheck) ApplyImport(_ context.Context, _ checks.Subject, _ []checks.Finding, destPaths []string) error {
	for _, path := range destPaths {
		if _, err := os.Stat(path); err != nil {
			return err
		}
	}
	c.applied = destPaths
	return nil
}

func newImportCheckFixture(t *testing.T, importChecks []checks.ImportCheck) (*wrtag.Config, string) {
	t.Helper()

	response, err := os.ReadFile(filepath.Join("cmd/wrtag/testdata/responses/musicbrainz/ws/2/release", importCheckReleaseID))
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(response)
	}))
	t.Cleanup(server.Close)

	tmp := t.TempDir()
	root := filepath.Join(tmp, "albums")
	require.NoError(t, os.MkdirAll(root, 0o755))

	var pathFormat pathformat.Format
	require.NoError(t, pathFormat.Parse(filepath.Join(root, "{{ .Release.ID }}", "{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}")))

	srcDir := filepath.Join(tmp, "src")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))
	flac, err := os.ReadFile("checks/testdata/empty.flac")
	require.NoError(t, err)
	for _, name := range []string{"01.flac", "02.flac", "03.flac"} {
		require.NoError(t, os.WriteFile(filepath.Join(srcDir, name), flac, 0o644))
	}

	cfg := &wrtag.Config{
		PathFormat: pathFormat,
		MusicBrainzClient: musicbrainz.MBClient{
			BaseURL:    server.URL + "/ws/2/",
			HTTPClient: server.Client(),
			Limiter:    rate.NewLimiter(rate.Inf, 1),
		},
		CoverUpgrade: wrtag.CoverUpgradeNever,
		FileMode:     0o644,
		ImportChecks: importChecks,
	}
	return cfg, srcDir
}

func snapshotDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	out := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, err)
		out[entry.Name()] = data
	}
	return out
}

func TestImportCheckWarnLeavesSourceUntouchedAndAppliesAfterTagging(t *testing.T) {
	t.Parallel()

	check := &testImportCheck{
		name: "warn",
		findings: []checks.Finding{{
			Severity: checks.SeverityWarning,
			Path:     "/src",
			Message:  "something",
		}},
	}
	cfg, srcDir := newImportCheckFixture(t, []checks.ImportCheck{{Check: check, Policy: checks.PolicyWarn}})
	before := snapshotDir(t, srcDir)

	result, err := wrtag.ProcessDir(context.Background(), cfg, wrtag.NewCopy(false), srcDir, wrtag.Always, importCheckReleaseID)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, 1, check.calls)
	assert.True(t, check.releaseOK)
	require.Len(t, check.applied, 3)
	for _, path := range check.applied {
		_, err := os.Stat(path)
		require.NoError(t, err)
	}
	assert.Equal(t, before, snapshotDir(t, srcDir))
}

func TestImportCheckPoliciesLeaveSourceUntouched(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		policy checks.Policy
		want   error
	}{
		{name: "skip-release", policy: checks.PolicySkipRelease, want: checks.ErrImportCheckSkipped},
		{name: "abort", policy: checks.PolicyAbort, want: checks.ErrImportCheckAborted},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			check := &testImportCheck{
				name: test.name,
				findings: []checks.Finding{{
					Severity: checks.SeverityError,
					Path:     "/src",
					Message:  "broken",
				}},
			}
			cfg, srcDir := newImportCheckFixture(t, []checks.ImportCheck{{Check: check, Policy: test.policy}})
			before := snapshotDir(t, srcDir)

			result, err := wrtag.ProcessDir(context.Background(), cfg, wrtag.NewMove(false), srcDir, wrtag.Always, importCheckReleaseID)
			require.ErrorIs(t, err, test.want)
			require.NotNil(t, result)
			assert.Equal(t, 1, check.calls)
			assert.Empty(t, check.applied)
			assert.Equal(t, before, snapshotDir(t, srcDir))
			_, statErr := os.Stat(filepath.Join(cfg.PathFormat.Root(), importCheckReleaseID))
			assert.ErrorIs(t, statErr, os.ErrNotExist)
		})
	}
}

func TestImportCheckNoFindingsIgnoresStopPolicy(t *testing.T) {
	t.Parallel()

	check := &testImportCheck{name: "clean"}
	cfg, srcDir := newImportCheckFixture(t, []checks.ImportCheck{{Check: check, Policy: checks.PolicyAbort}})

	result, err := wrtag.ProcessDir(context.Background(), cfg, wrtag.NewCopy(false), srcDir, wrtag.Always, importCheckReleaseID)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, 1, check.calls)
	require.Len(t, check.applied, 3)
	_, statErr := os.Stat(filepath.Join(cfg.PathFormat.Root(), importCheckReleaseID))
	assert.NoError(t, statErr)
}
