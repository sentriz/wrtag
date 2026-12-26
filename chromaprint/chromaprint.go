// Package chromaprint provides a wrapper for the fpcalc command-line tool
// to generate Chromaprint audio fingerprints for AcoustID lookups.
package chromaprint

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

var (
	ErrNoFpcalc         = errors.New("fpcalc not found in PATH")
	ErrInvalidOutput    = errors.New("invalid fpcalc output")
	ErrEmptyFingerprint = errors.New("empty fingerprint")
)

const FpcalcCommand = "fpcalc"

// Fingerprint is the duration and fingerprint string produced by fpcalc.
type Fingerprint struct {
	Duration    int
	Fingerprint string
}

// Check verifies the fpcalc binary is available in PATH.
func Check() error {
	if _, err := exec.LookPath(FpcalcCommand); err != nil {
		return fmt.Errorf("%w: %w", ErrNoFpcalc, err)
	}
	return nil
}

// Calculate runs fpcalc on path and returns its parsed output.
func Calculate(ctx context.Context, path string) (Fingerprint, error) {
	if err := Check(); err != nil {
		return Fingerprint{}, err
	}

	cmd := exec.CommandContext(ctx, FpcalcCommand, path) //nolint:gosec // args are only the fpcalc command and path

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	slog.DebugContext(ctx, "starting subprocess", "command", cmd.Args)

	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			if strings.Contains(stderr.String(), "Empty fingerprint") {
				return Fingerprint{}, fmt.Errorf("%w: run fpcalc: %w: stderr: %q", ErrEmptyFingerprint, err, stderr.String())
			}
			return Fingerprint{}, fmt.Errorf("run fpcalc: %w: stderr: %q", err, stderr.String())
		}
		return Fingerprint{}, fmt.Errorf("run fpcalc: %w", err)
	}

	fp, err := parseOutput(stdout.String())
	if err != nil {
		if stderr.Len() > 0 {
			return Fingerprint{}, fmt.Errorf("%w: stderr: %q", err, stderr.String())
		}
		return Fingerprint{}, err
	}
	return fp, nil
}

func parseOutput(out string) (Fingerprint, error) {
	var fp Fingerprint
	var haveDuration, haveFingerprint bool

	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(key)) {
		case "DURATION":
			// Older fpcalc builds print decimal durations, e.g. DURATION=123.9.
			// AcoustID expects whole seconds, so truncate the parsed float.
			duration, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
				if err == nil {
					err = errors.New("duration out of range")
				}
				return Fingerprint{}, fmt.Errorf("%w: parse duration: %w", ErrInvalidOutput, err)
			}
			fp.Duration = int(duration)
			haveDuration = true
		case "FINGERPRINT":
			fp.Fingerprint = strings.TrimSpace(value)
			haveFingerprint = true
		}
	}
	if err := scanner.Err(); err != nil {
		return Fingerprint{}, fmt.Errorf("scan fpcalc output: %w", err)
	}
	if !haveDuration || !haveFingerprint || fp.Fingerprint == "" {
		return Fingerprint{}, ErrInvalidOutput
	}
	return fp, nil
}
