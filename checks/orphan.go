package checks

import (
	"context"
	"path/filepath"
	"slices"

	"go.senan.xyz/wrtag/coverparse"
	"go.senan.xyz/wrtag/tags"
)

const NameOrphan = "orphan"

// OrphanCheck reports files that are not audio, not cover art, and not
// matched by a keep-file pattern.
type OrphanCheck struct {
	keepPatterns []string
}

// NewOrphanCheck returns an orphan check keeping files matched by the given
// glob patterns.
func NewOrphanCheck(keepFiles map[string]struct{}) *OrphanCheck {
	patterns := make([]string, 0, len(keepFiles))
	for pattern := range keepFiles {
		patterns = append(patterns, pattern)
	}
	slices.Sort(patterns)
	return &OrphanCheck{keepPatterns: patterns}
}

func (c *OrphanCheck) Name() string { return NameOrphan }

func (c *OrphanCheck) Check(_ context.Context, subject Subject) ([]Finding, error) {
	var findings []Finding
	for _, path := range subject.Files {
		if tags.CanRead(path) {
			continue
		}
		if coverparse.IsCover(path) {
			continue
		}
		if c.keep(path) {
			continue
		}
		findings = append(findings, Finding{
			Check:    c.Name(),
			Severity: SeverityWarning,
			Path:     path,
			Message:  "orphan file",
		})
	}
	return findings, nil
}

func (c *OrphanCheck) keep(path string) bool {
	base := filepath.Base(path)
	for _, pattern := range c.keepPatterns {
		if matched, err := filepath.Match(pattern, base); err == nil && matched {
			return true
		}
	}
	return false
}
