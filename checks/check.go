// Package checks provides a shared framework for diagnostic checks run either
// over an existing library or during an import.
package checks

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.senan.xyz/wrtag/musicbrainz"
)

// Severity describes how serious a finding is.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// ParseSeverity parses a finding severity from a string.
func ParseSeverity(s string) (Severity, error) {
	switch s := Severity(s); s {
	case SeverityInfo, SeverityWarning, SeverityError:
		return s, nil
	default:
		return "", fmt.Errorf("unknown severity %q", s)
	}
}

func (s Severity) rank() int {
	switch s {
	case SeverityError:
		return 2
	case SeverityWarning:
		return 1
	default:
		return 0
	}
}

// Check reports findings for a subject.
type Check interface {
	Name() string
	Check(ctx context.Context, subject Subject) ([]Finding, error)
}

// Finding is a single diagnostic result emitted by a check.
type Finding struct {
	Check    string         `json:"check"`
	Severity Severity       `json:"severity"`
	Path     string         `json:"path"`
	Message  string         `json:"message"`
	Data     map[string]any `json:"data,omitempty"`
}

// Subject describes a release directory being checked.
type Subject struct {
	// Root is the configured library root, when known.
	Root string
	// Dir is the release directory.
	Dir string
	// Files are the regular files under Dir, sorted by path.
	Files []string
	// Tracks are readable audio files and their tags. For lint walker
	// subjects they are sorted by path; for import subjects they are in
	// release track order matching destination paths.
	Tracks []Track
	// Release is the matched MusicBrainz release, when available.
	Release *musicbrainz.Release
}

// Track is an audio file and its normalized tags.
type Track struct {
	Path string
	Tags map[string][]string
}

// Registry holds named checks.
type Registry struct {
	checks map[string]Check
}

// NewRegistry returns an empty check registry.
func NewRegistry() *Registry {
	return &Registry{checks: map[string]Check{}}
}

// Register adds a check to the registry.
func (r *Registry) Register(c Check) error {
	name := c.Name()
	if name == "" {
		return errors.New("check name must not be empty")
	}
	if _, ok := r.checks[name]; ok {
		return fmt.Errorf("check %q already registered", name)
	}
	r.checks[name] = c
	return nil
}

// Lookup returns the check with the given name.
func (r *Registry) Lookup(name string) (Check, bool) {
	c, ok := r.checks[name]
	return c, ok
}

// Names returns all registered check names in sorted order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.checks))
	for name := range r.checks {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Select returns the named checks, or all registered checks sorted by name
// when names is empty. Duplicate names are ignored.
func (r *Registry) Select(names []string) ([]Check, error) {
	if len(names) == 0 {
		names = r.Names()
	}

	var selected []Check
	var seen = map[string]struct{}{}
	for _, name := range names {
		if _, ok := seen[name]; ok {
			continue
		}
		c, ok := r.checks[name]
		if !ok {
			return nil, fmt.Errorf("unknown check %q", name)
		}
		seen[name] = struct{}{}
		selected = append(selected, c)
	}
	return selected, nil
}
