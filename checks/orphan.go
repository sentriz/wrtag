package checks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.senan.xyz/wrtag/coverparse"
	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/tags"
)

const NameOrphan = "orphan"

// OrphanCheck reports files that are not audio, not cover art, and not
// matched by a keep-file pattern.
type OrphanCheck struct {
	keepPatterns []string
}

// NewOrphanCheck returns an orphan check keeping files matched by the given
// glob patterns. Patterns are matched against the release directory the same
// way wrtag's keep-file handling does.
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
	kept := map[string]struct{}{}
	for _, pattern := range c.keepPatterns {
		matches, err := fileutil.GlobDir(subject.Dir, pattern)
		if err != nil {
			return nil, fmt.Errorf("glob keep file %q: %w", pattern, err)
		}
		for _, match := range matches {
			info, err := os.Stat(match)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("stat keep file %q: %w", match, err)
			}
			if info.Mode().IsRegular() {
				kept[filepath.Clean(match)] = struct{}{}
			}
		}
	}

	var findings []Finding
	for _, path := range subject.Files {
		if tags.CanRead(path) {
			continue
		}
		if coverparse.IsCover(path) {
			continue
		}
		if _, ok := kept[filepath.Clean(path)]; ok {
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
