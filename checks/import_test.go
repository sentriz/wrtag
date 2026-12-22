package checks_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
)

type fakeImportCheck struct {
	name     string
	findings []checks.Finding
	err      error
	calls    int
}

func (c *fakeImportCheck) Name() string { return c.name }

func (c *fakeImportCheck) Check(_ context.Context, _ checks.Subject) ([]checks.Finding, error) {
	c.calls++
	return c.findings, c.err
}

type fakeImportApplier struct {
	*fakeImportCheck
	applied   int
	subject   checks.Subject
	findings  []checks.Finding
	destPaths []string
	applyErr  error
}

func (a *fakeImportApplier) ApplyImport(_ context.Context, subject checks.Subject, findings []checks.Finding, destPaths []string) error {
	a.applied++
	a.subject = subject
	a.findings = findings
	a.destPaths = destPaths
	return a.applyErr
}

func TestParsePolicy(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"warn", "skip-release", "abort"} {
		got, err := checks.ParsePolicy(s)
		require.NoError(t, err)
		assert.Equal(t, checks.Policy(s), got)
	}
	_, err := checks.ParsePolicy("bogus")
	require.Error(t, err)
	assert.ErrorContains(t, err, `unknown import check policy "bogus"`)
}

func TestParseImportSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    checks.ImportSpec
		wantErr bool
	}{
		{
			in:   "duplicate",
			want: checks.ImportSpec{Name: "duplicate", Policy: checks.PolicyWarn},
		},
		{
			in:   "duplicates warn",
			want: checks.ImportSpec{Name: "duplicates", Policy: checks.PolicyWarn},
		},
		{
			in:   "duplicates skip-release",
			want: checks.ImportSpec{Name: "duplicates", Policy: checks.PolicySkipRelease},
		},
		{
			in:   "badfiles abort",
			want: checks.ImportSpec{Name: "badfiles", Policy: checks.PolicyAbort},
		},
		{
			in:   "transcode deep sample-duration 30",
			want: checks.ImportSpec{Name: "transcode", Policy: checks.PolicyWarn, Options: "deep sample-duration 30"},
		},
		{
			in:   "  transcode   abort  deep   sample-duration 30  ",
			want: checks.ImportSpec{Name: "transcode", Policy: checks.PolicyAbort, Options: "deep sample-duration 30"},
		},
		{
			in:      "",
			wantErr: true,
		},
		{
			in:      "   ",
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.in, func(t *testing.T) {
			t.Parallel()
			got, err := checks.ParseImportSpec(test.in)
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestRegisterAndNew(t *testing.T) {
	checks.Register("test-register-new", func(options string) (checks.Check, error) {
		if options != "opt" {
			return nil, errors.New("bad options")
		}
		return fakeCheck{name: "test-register-new"}, nil
	})
	assert.Panics(t, func() {
		checks.Register("test-register-new", func(string) (checks.Check, error) { return nil, nil })
	})

	c, err := checks.New("test-register-new", "opt")
	require.NoError(t, err)
	assert.Equal(t, "test-register-new", c.Name())

	_, err = checks.New("test-register-new", "wrong")
	require.Error(t, err)

	_, err = checks.New("test-register-missing", "")
	require.Error(t, err)
	assert.ErrorContains(t, err, `check "test-register-missing" not found`)
}

func TestRunImportPolicies(t *testing.T) {
	t.Parallel()

	subject := checks.Subject{
		Root:   "/music",
		Dir:    "/music/release",
		Files:  []string{"/music/release/01.flac"},
		Tracks: []checks.Track{{Path: "/music/release/01.flac", Tags: map[string][]string{}}},
	}

	t.Run("warn logs and continues", func(t *testing.T) {
		t.Parallel()
		first := &fakeImportCheck{
			name: "first",
			findings: []checks.Finding{{
				Severity: checks.SeverityWarning,
				Path:     subject.Dir,
				Message:  "something",
			}},
		}
		second := &fakeImportCheck{name: "second"}

		results, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: first, Policy: checks.PolicyWarn},
			{Check: second, Policy: ""},
		}, subject)
		require.NoError(t, err)
		assert.NotNil(t, results)
		assert.Equal(t, 1, first.calls)
		assert.Equal(t, 1, second.calls)
	})

	t.Run("skip-release stops when there are findings", func(t *testing.T) {
		t.Parallel()
		first := &fakeImportCheck{name: "first", findings: []checks.Finding{{
			Severity: checks.SeverityWarning,
			Path:     subject.Dir,
			Message:  "something",
		}}}
		second := &fakeImportCheck{name: "second"}
		_, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: first, Policy: checks.PolicySkipRelease},
			{Check: second, Policy: checks.PolicyWarn},
		}, subject)
		require.ErrorIs(t, err, checks.ErrImportCheckSkipped)
		assert.Equal(t, 1, first.calls)
		assert.Zero(t, second.calls)
	})

	t.Run("abort stops when there are findings", func(t *testing.T) {
		t.Parallel()
		first := &fakeImportCheck{name: "first"}
		second := &fakeImportCheck{name: "second", findings: []checks.Finding{{
			Severity: checks.SeverityError,
			Path:     subject.Dir,
			Message:  "broken",
		}}}
		_, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: first, Policy: checks.PolicyWarn},
			{Check: second, Policy: checks.PolicyAbort},
		}, subject)
		require.ErrorIs(t, err, checks.ErrImportCheckAborted)
		assert.Equal(t, 1, first.calls)
		assert.Equal(t, 1, second.calls)
	})

	t.Run("no findings continues despite stop policies", func(t *testing.T) {
		t.Parallel()
		first := &fakeImportCheck{name: "first"}
		second := &fakeImportCheck{name: "second"}
		third := &fakeImportCheck{name: "third"}
		_, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: first, Policy: checks.PolicySkipRelease},
			{Check: second, Policy: checks.PolicyAbort},
			{Check: third, Policy: checks.PolicyWarn},
		}, subject)
		require.NoError(t, err)
		assert.Equal(t, 1, first.calls)
		assert.Equal(t, 1, second.calls)
		assert.Equal(t, 1, third.calls)
	})

	t.Run("check error", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom")
		_, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: &fakeImportCheck{name: "broken", err: boom}, Policy: checks.PolicyWarn},
		}, subject)
		require.ErrorIs(t, err, boom)
		assert.ErrorContains(t, err, `import check "broken"`)
	})

	t.Run("unknown policy", func(t *testing.T) {
		t.Parallel()
		_, err := checks.RunImport(context.Background(), []checks.ImportCheck{
			{Check: &fakeImportCheck{name: "bad"}, Policy: "nope"},
		}, subject)
		require.Error(t, err)
		assert.ErrorContains(t, err, `unknown import check policy "nope"`)
	})
}

func TestImportResultsApplyCachesFindings(t *testing.T) {
	t.Parallel()

	subject := checks.Subject{
		Root:  "/music",
		Dir:   "/src",
		Files: []string{"/src/01.flac"},
		Tracks: []checks.Track{{
			Path: "/src/01.flac",
			Tags: map[string][]string{"TITLE": {"One"}},
		}},
	}
	check := &fakeImportApplier{
		fakeImportCheck: &fakeImportCheck{
			name: "tagwriter",
			findings: []checks.Finding{{
				Severity: checks.SeverityWarning,
				Path:     subject.Dir,
				Message:  "maybe fake",
			}},
		},
	}
	plain := &fakeImportCheck{name: "plain"}

	results, err := checks.RunImport(context.Background(), []checks.ImportCheck{
		{Check: check, Policy: checks.PolicyWarn},
		{Check: plain, Policy: checks.PolicyWarn},
	}, subject)
	require.NoError(t, err)
	assert.Equal(t, 1, check.calls)

	destPaths := []string{"/music/album/01.flac"}
	require.NoError(t, results.Apply(context.Background(), destPaths))

	assert.Equal(t, 1, check.calls, "check must not be re-run during apply")
	assert.Equal(t, 1, check.applied)
	assert.Equal(t, subject, check.subject)
	assert.Equal(t, destPaths, check.destPaths)
	require.Len(t, check.findings, 1)
	assert.Equal(t, "tagwriter", check.findings[0].Check)
	assert.Equal(t, "maybe fake", check.findings[0].Message)

	// checks without ImportApplier are skipped, and nil results are safe
	var nilResults *checks.ImportResults
	require.NoError(t, nilResults.Apply(context.Background(), destPaths))
}

func TestImportResultsApplyError(t *testing.T) {
	t.Parallel()

	boom := errors.New("apply boom")
	check := &fakeImportApplier{
		fakeImportCheck: &fakeImportCheck{name: "tagwriter"},
		applyErr:        boom,
	}
	results, err := checks.RunImport(context.Background(), []checks.ImportCheck{
		{Check: check, Policy: checks.PolicyWarn},
	}, checks.Subject{Dir: "/src"})
	require.NoError(t, err)

	err = results.Apply(context.Background(), []string{"/music/01.flac"})
	require.ErrorIs(t, err, boom)
	assert.ErrorContains(t, err, `apply import check "tagwriter"`)
}

func TestNewSubjectPreservesTrackOrder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "disc2"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "disc2", "02.flac"), []byte("two"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "01.flac"), []byte("one"), 0o644))

	tracks := []checks.Track{
		{Path: filepath.Join(dir, "disc2", "02.flac"), Tags: map[string][]string{"TRACKNUMBER": {"2"}}},
		{Path: filepath.Join(dir, "01.flac"), Tags: map[string][]string{"TRACKNUMBER": {"1"}}},
	}
	subject, err := checks.NewSubject("/music", dir, tracks)
	require.NoError(t, err)
	assert.Equal(t, "/music", subject.Root)
	assert.Equal(t, dir, subject.Dir)
	assert.Equal(t, []string{
		filepath.Join(dir, "01.flac"),
		filepath.Join(dir, "disc2", "02.flac"),
	}, subject.Files)
	assert.Equal(t, tracks, subject.Tracks)
}
