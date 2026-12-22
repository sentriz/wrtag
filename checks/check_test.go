package checks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
)

type fakeCheck struct {
	name string
	fn   func(checks.Subject) ([]checks.Finding, error)
}

func (f fakeCheck) Name() string { return f.name }

func (f fakeCheck) Check(_ context.Context, subject checks.Subject) ([]checks.Finding, error) {
	if f.fn == nil {
		return nil, nil
	}
	return f.fn(subject)
}

func TestRegistry(t *testing.T) {
	t.Parallel()

	reg := checks.NewRegistry()
	require.NoError(t, reg.Register(fakeCheck{name: "z"}))
	require.NoError(t, reg.Register(fakeCheck{name: "a"}))
	require.Error(t, reg.Register(fakeCheck{name: ""}))
	require.Error(t, reg.Register(fakeCheck{name: "a"}))

	assert.Equal(t, []string{"a", "z"}, reg.Names())

	c, ok := reg.Lookup("a")
	assert.True(t, ok)
	assert.Equal(t, "a", c.Name())
	_, ok = reg.Lookup("nope")
	assert.False(t, ok)

	all, err := reg.Select(nil)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, []string{"a", "z"}, []string{all[0].Name(), all[1].Name()})

	some, err := reg.Select([]string{"z", "z", "a"})
	require.NoError(t, err)
	assert.Equal(t, []string{"z", "a"}, []string{some[0].Name(), some[1].Name()})

	_, err = reg.Select([]string{"nope"})
	require.ErrorContains(t, err, `unknown check "nope"`)
}

func TestParseSeverityAndThreshold(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"info", "warning", "error"} {
		got, err := checks.ParseSeverity(s)
		require.NoError(t, err)
		assert.Equal(t, checks.Severity(s), got)
	}
	_, err := checks.ParseSeverity("bogus")
	require.Error(t, err)

	findings := []checks.Finding{
		{Check: "x", Severity: checks.SeverityInfo, Message: "info"},
		{Check: "x", Severity: checks.SeverityWarning, Message: "warn"},
	}
	assert.True(t, checks.HasFindingsAtOrAbove(findings, checks.SeverityInfo))
	assert.True(t, checks.HasFindingsAtOrAbove(findings, checks.SeverityWarning))
	assert.False(t, checks.HasFindingsAtOrAbove(findings, checks.SeverityError))
}

func TestOutputFormats(t *testing.T) {
	t.Parallel()

	findings := []checks.Finding{
		{Check: "tags", Severity: checks.SeverityError, Path: "/music/a/1.flac", Message: "missing required tag TITLE"},
		{Check: "orphan", Severity: checks.SeverityWarning, Path: "/music/a/notes.txt", Message: "orphan file", Data: map[string]any{"key": "value"}},
		{Check: "path", Severity: checks.SeverityWarning, Message: "no path configured"},
	}

	t.Run("human", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		require.NoError(t, checks.WriteFindings(&buf, findings, checks.OutputHuman))
		assert.Equal(t, strings.Join([]string{
			"/music/a/1.flac: missing required tag TITLE [tags/error]",
			"/music/a/notes.txt: orphan file [orphan/warning]",
			"no path configured [path/warning]",
			"",
		}, "\n"), buf.String())
	})

	t.Run("json", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		require.NoError(t, checks.WriteFindings(&buf, findings, checks.OutputJSON))
		var got []checks.Finding
		require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
		assert.Equal(t, findings, got)
	})

	t.Run("json empty", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		require.NoError(t, checks.WriteFindings(&buf, nil, checks.OutputJSON))
		assert.Equal(t, "[]\n", buf.String())
	})

	t.Run("jsonl", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		require.NoError(t, checks.WriteFindings(&buf, findings, checks.OutputJSONL))
		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, len(findings))
		for i, line := range lines {
			var got checks.Finding
			require.NoError(t, json.Unmarshal([]byte(line), &got))
			assert.Equal(t, findings[i], got)
		}
	})
}

func TestWalkLibrary(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	relB := filepath.Join(root, "b", "rel-b")
	relA := filepath.Join(root, "a", "rel-a")
	require.NoError(t, os.MkdirAll(relB, 0o755))
	require.NoError(t, os.MkdirAll(relA, 0o755))

	flac, err := os.ReadFile("testdata/empty.flac")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(relA, "track.flac"), flac, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(relA, "notes.txt"), []byte("notes"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(relB, "track.info"), []byte("info"), 0o644))

	var subjects []checks.Subject
	err = checks.WalkLibrary(context.Background(), root, nil, func(s checks.Subject) error {
		subjects = append(subjects, s)
		return nil
	})
	require.NoError(t, err)
	require.Len(t, subjects, 2)

	assert.Equal(t, checks.Subject{
		Root:  root,
		Dir:   relA,
		Files: []string{filepath.Join(relA, "notes.txt"), filepath.Join(relA, "track.flac")},
		Tracks: []checks.Track{
			{Path: filepath.Join(relA, "track.flac"), Tags: map[string][]string{}},
		},
	}, subjects[0])
	assert.Equal(t, relB, subjects[1].Dir)
	assert.Equal(t, []string{filepath.Join(relB, "track.info")}, subjects[1].Files)
	assert.Empty(t, subjects[1].Tracks)

	// duplicated and overlapping paths are deduplicated and sorted
	leaves, err := checks.LibraryDirs(root, []string{relB, root, relA})
	require.NoError(t, err)
	assert.Equal(t, []string{relA, relB}, leaves)

	_, err = checks.LibraryDirs(root, []string{filepath.Join(root, "missing")})
	require.Error(t, err)
	assert.ErrorContains(t, err, "walk")
}

func TestRunDeterministicOrder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	relA := filepath.Join(root, "a", "rel-a")
	relB := filepath.Join(root, "b", "rel-b")
	require.NoError(t, os.MkdirAll(relA, 0o755))
	require.NoError(t, os.MkdirAll(relB, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(relA, "one.txt"), []byte("one"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(relB, "two.txt"), []byte("two"), 0o644))

	checkA := fakeCheck{name: "a", fn: func(s checks.Subject) ([]checks.Finding, error) {
		return []checks.Finding{
			{Check: "a", Severity: checks.SeverityError, Path: s.Dir, Message: "z"},
			{Check: "a", Severity: checks.SeverityWarning, Path: s.Dir, Message: "w"},
		}, nil
	}}
	checkB := fakeCheck{name: "b", fn: func(s checks.Subject) ([]checks.Finding, error) {
		return []checks.Finding{
			// leaving Check empty uses the check name
			{Severity: checks.SeverityError, Path: s.Dir, Message: "m"},
		}, nil
	}}

	findings, err := checks.Run(context.Background(), []checks.Check{checkB, checkA}, root, nil)
	require.NoError(t, err)
	require.Len(t, findings, 6)

	var got []string
	for _, f := range findings {
		got = append(got, f.Path+"|"+f.Check+"|"+string(f.Severity)+"|"+f.Message)
	}
	assert.Equal(t, []string{
		relA + "|a|warning|w",
		relA + "|a|error|z",
		relA + "|b|error|m",
		relB + "|a|warning|w",
		relB + "|a|error|z",
		relB + "|b|error|m",
	}, got)
}

func TestRunCheckError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(root, 0o755))

	boom := errors.New("boom")
	c := fakeCheck{name: "a", fn: func(checks.Subject) ([]checks.Finding, error) {
		return nil, boom
	}}

	_, err := checks.Run(context.Background(), []checks.Check{c}, root, []string{root})
	require.ErrorIs(t, err, boom)
	assert.ErrorContains(t, err, `check "a"`)
}
