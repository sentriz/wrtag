package checks

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync"
)

// Select returns the named checks from available in the requested order.
// Duplicate names are ignored. When names is empty, all available checks are
// returned.
func Select(available []Check, names []string) ([]Check, error) {
	if len(names) == 0 {
		return slices.Clone(available), nil
	}
	byName := make(map[string]Check, len(available))
	for _, c := range available {
		byName[c.Name()] = c
	}

	selected := make([]Check, 0, len(names))
	seen := map[string]struct{}{}
	for _, name := range names {
		if _, ok := seen[name]; ok {
			continue
		}
		c, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown check %q", name)
		}
		seen[name] = struct{}{}
		selected = append(selected, c)
	}
	return selected, nil
}

// Run walks the library and runs checks against each release subject. Check
// and subject loading errors are reported as findings so one bad release does
// not abort the whole run. Findings are returned in deterministic order.
func Run(ctx context.Context, checks []Check, root string, dirs []string) ([]Finding, error) {
	releaseDirs, err := LibraryDirs(root, dirs)
	if err != nil {
		return nil, err
	}
	if len(releaseDirs) == 0 {
		return nil, nil
	}

	workers := min(runtime.NumCPU(), len(releaseDirs))
	if workers < 1 {
		workers = 1
	}

	var (
		mu       sync.Mutex
		findings []Finding
		wg       sync.WaitGroup
	)
	jobs := make(chan string)
	for range workers {
		wg.Go(func() {
			for dir := range jobs {
				if ctx.Err() != nil {
					return
				}
				fs := checkDir(ctx, checks, root, dir)
				if len(fs) == 0 {
					continue
				}
				mu.Lock()
				findings = append(findings, fs...)
				mu.Unlock()
			}
		})
	}
	go func() {
		defer close(jobs)
		for _, dir := range releaseDirs {
			select {
			case <-ctx.Done():
				return
			case jobs <- dir:
			}
		}
	}()
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	SortFindings(findings)
	return findings, nil
}

func checkDir(ctx context.Context, checks []Check, root, dir string) []Finding {
	subject, err := LoadSubject(root, dir)
	if err != nil {
		subject = Subject{Root: root, Dir: dir, Errors: []error{err}}
	}

	var findings []Finding
	for _, err := range subject.Errors {
		findings = append(findings, Finding{
			Check:    NameRead,
			Severity: SeverityError,
			Path:     subject.Dir,
			Message:  err.Error(),
		})
	}
	for _, c := range checks {
		if ctx.Err() != nil {
			return findings
		}
		fs, err := c.Check(ctx, subject)
		if err != nil {
			if ctx.Err() != nil {
				return findings
			}
			findings = append(findings, Finding{
				Check:    c.Name(),
				Severity: SeverityError,
				Path:     subject.Dir,
				Message:  err.Error(),
			})
			continue
		}
		for i := range fs {
			if fs[i].Check == "" {
				fs[i].Check = c.Name()
			}
			findings = append(findings, fs[i])
		}
	}
	return findings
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
