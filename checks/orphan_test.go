package checks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
)

func TestOrphanCheck(t *testing.T) {
	t.Parallel()

	check := checks.NewOrphanCheck(map[string]struct{}{
		"*.log": {},
		"*.cue": {},
	})
	assert.Equal(t, "orphan", check.Name())

	findings, err := check.Check(context.Background(), checks.Subject{
		Dir: "/music/release",
		Files: []string{
			"/music/release/01 Track.flac",
			"/music/release/cover.jpg",
			"/music/release/rip.log",
			"/music/release/rip.cue",
			"/music/release/stray.bin",
		},
	})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, checks.Finding{
		Check:    "orphan",
		Severity: checks.SeverityWarning,
		Path:     "/music/release/stray.bin",
		Message:  "orphan file",
	}, findings[0])
}
