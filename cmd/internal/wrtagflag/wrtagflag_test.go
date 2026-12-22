package wrtagflag

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/checks"
)

type parserTestCheck struct {
	name string
}

func (c parserTestCheck) Name() string { return c.name }

func (c parserTestCheck) Check(_ context.Context, _ checks.Subject) ([]checks.Finding, error) {
	return nil, nil
}

func TestImportCheckParser(t *testing.T) {
	var gotOptions []string
	checks.Register("wrtagflag-test-check", func(options string) (checks.Check, error) {
		gotOptions = append(gotOptions, options)
		return parserTestCheck{name: "wrtagflag-test-check"}, nil
	})

	var importChecks []checks.ImportCheck
	parser := importCheckParser{checks: &importChecks}

	require.NoError(t, parser.Set("wrtagflag-test-check skip-release deep sample-duration 30"))
	require.Len(t, importChecks, 1)
	assert.Equal(t, "wrtagflag-test-check", importChecks[0].Check.Name())
	assert.Equal(t, checks.PolicySkipRelease, importChecks[0].Policy)
	assert.Equal(t, []string{"deep sample-duration 30"}, gotOptions)
	assert.Equal(t, "wrtagflag-test-check skip-release", parser.String())

	require.NoError(t, parser.Set("wrtagflag-test-check"))
	require.Len(t, importChecks, 2)
	assert.Equal(t, checks.PolicyWarn, importChecks[1].Policy)
	assert.Equal(t, []string{"deep sample-duration 30", ""}, gotOptions)

	err := parser.Set("wrtagflag-test-missing")
	require.Error(t, err)
	assert.ErrorContains(t, err, `import check "wrtagflag-test-missing"`)
}
