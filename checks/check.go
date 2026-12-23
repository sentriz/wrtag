// Package checks provides a shared framework for diagnostic checks run either
// over an existing library or during an import.
package checks

import (
	"context"
	"fmt"

	"go.senan.xyz/wrtag/library"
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
	// Files are the regular files directly in Dir and one directory below,
	// sorted by path.
	Files []string
	// Tracks are readable audio files, sorted in playback order.
	Tracks []Track
	// Errors holds per-file errors encountered while loading the subject.
	Errors []error
}

// Track is an audio file and its raw tags, keyed as stored in the file. Use
// tags/normtag to look up normalized tag names.
type Track = library.Track
