package checks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// Policy describes what an import check does with its findings.
type Policy string

const (
	PolicyWarn        Policy = "warn"
	PolicySkipRelease Policy = "skip-release"
	PolicyAbort       Policy = "abort"
)

var (
	// ErrImportCheckSkipped is returned when an import check policy skips a release.
	ErrImportCheckSkipped = errors.New("import check skipped release")
	// ErrImportCheckAborted is returned when an import check policy aborts an import.
	ErrImportCheckAborted = errors.New("import check aborted")
)

// ParsePolicy parses an import check policy from a string.
func ParsePolicy(s string) (Policy, error) {
	switch p := Policy(s); p {
	case PolicyWarn, PolicySkipRelease, PolicyAbort:
		return p, nil
	default:
		return "", fmt.Errorf("unknown import check policy %q", s)
	}
}

// ImportSpec is a parsed import-check option from the global config.
type ImportSpec struct {
	Name    string
	Policy  Policy
	Options string
}

// ParseImportSpec parses `<name> [policy] [options...]`. The policy is
// optional and defaults to warn.
func ParseImportSpec(value string) (ImportSpec, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ImportSpec{}, errors.New("import check name must not be empty")
	}

	spec := ImportSpec{Name: fields[0], Policy: PolicyWarn}
	rest := fields[1:]
	if len(rest) > 0 {
		if policy, err := ParsePolicy(rest[0]); err == nil {
			spec.Policy = policy
			rest = rest[1:]
		}
		spec.Options = strings.Join(rest, " ")
	}
	return spec, nil
}

// ImportCheck pairs a check with its import policy.
type ImportCheck struct {
	Check  Check
	Policy Policy
}

// Factory constructs a check from its import-check options.
type Factory func(options string) (Check, error)

var factories = map[string]Factory{}

// Register registers a check factory by name.
func Register(name string, factory Factory) {
	if name == "" {
		panic("check name must not be empty")
	}
	if _, ok := factories[name]; ok {
		panic(fmt.Errorf("check %q already registered", name))
	}
	factories[name] = factory
}

// New constructs a registered check with the given options.
func New(name, options string) (Check, error) {
	factory, ok := factories[name]
	if !ok {
		return nil, fmt.Errorf("check %q not found", name)
	}
	return factory(options)
}

// ImportApplier is an optional interface implemented by checks that write
// cached results to destination files after a release has been tagged.
type ImportApplier interface {
	ApplyImport(ctx context.Context, subject Subject, findings []Finding, destPaths []string) error
}

// ImportResults holds pre-import check findings for post-tag application.
type ImportResults struct {
	subject Subject
	results []importResult
}

type importResult struct {
	check    Check
	findings []Finding
}

// RunImport runs import checks against subject and applies their policies.
// Warn findings are logged and cached for later application. Skip-release and
// abort stop the run and return ErrImportCheckSkipped or ErrImportCheckAborted.
func RunImport(ctx context.Context, importChecks []ImportCheck, subject Subject) (*ImportResults, error) {
	results := &ImportResults{subject: subject}
	for _, ic := range importChecks {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if ic.Check == nil {
			return results, errors.New("import check must not be nil")
		}
		policy := ic.Policy
		if policy == "" {
			policy = PolicyWarn
		}
		if _, err := ParsePolicy(string(policy)); err != nil {
			return results, fmt.Errorf("import check %q: %w", ic.Check.Name(), err)
		}

		findings, err := ic.Check.Check(ctx, subject)
		if err != nil {
			return results, fmt.Errorf("import check %q: %w", ic.Check.Name(), err)
		}
		for i := range findings {
			if findings[i].Check == "" {
				findings[i].Check = ic.Check.Name()
			}
		}
		SortFindings(findings)
		results.results = append(results.results, importResult{check: ic.Check, findings: findings})
		logImportFindings(ctx, findings)
		if len(findings) == 0 {
			continue
		}

		switch policy {
		case PolicyWarn:
			continue
		case PolicySkipRelease:
			return results, fmt.Errorf("%w: check %q", ErrImportCheckSkipped, ic.Check.Name())
		case PolicyAbort:
			return results, fmt.Errorf("%w: check %q", ErrImportCheckAborted, ic.Check.Name())
		default:
			return results, fmt.Errorf("import check %q: unknown policy %q", ic.Check.Name(), policy)
		}
	}
	return results, nil
}

func logImportFindings(ctx context.Context, findings []Finding) {
	for _, f := range findings {
		slog.WarnContext(ctx, "import check finding",
			"check", f.Check,
			"severity", string(f.Severity),
			"path", f.Path,
			"message", f.Message,
		)
	}
}

// Apply calls ImportApplier on checks that implement it, passing their cached
// findings and the destination paths for the imported release.
func (r *ImportResults) Apply(ctx context.Context, destPaths []string) error {
	if r == nil {
		return nil
	}
	for _, res := range r.results {
		applier, ok := res.check.(ImportApplier)
		if !ok {
			continue
		}
		if err := applier.ApplyImport(ctx, r.subject, res.findings, destPaths); err != nil {
			return fmt.Errorf("apply import check %q: %w", res.check.Name(), err)
		}
	}
	return nil
}
