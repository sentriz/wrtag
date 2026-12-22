package checks

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// Run walks the library and runs checks against each release subject. Findings
// are returned in deterministic order.
func Run(ctx context.Context, checks []Check, root string, dirs []string) ([]Finding, error) {
	var findings []Finding
	err := WalkLibrary(ctx, root, dirs, func(subject Subject) error {
		for _, c := range checks {
			if err := ctx.Err(); err != nil {
				return err
			}
			fs, err := c.Check(ctx, subject)
			if err != nil {
				return fmt.Errorf("check %q on %q: %w", c.Name(), subject.Dir, err)
			}
			for i := range fs {
				if fs[i].Check == "" {
					fs[i].Check = c.Name()
				}
				findings = append(findings, fs[i])
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	SortFindings(findings)
	return findings, nil
}

// SortFindings sorts findings in deterministic order.
func SortFindings(findings []Finding) {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.Check, b.Check),
			cmp.Compare(a.Severity.rank(), b.Severity.rank()),
			cmp.Compare(a.Message, b.Message),
		)
	})
}

// HasFindingsAtOrAbove reports whether any finding has at least the given severity.
func HasFindingsAtOrAbove(findings []Finding, severity Severity) bool {
	for _, f := range findings {
		if f.Severity.rank() >= severity.rank() {
			return true
		}
	}
	return false
}
