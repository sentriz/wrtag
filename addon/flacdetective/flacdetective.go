// Package flacdetective provides an addon that runs flac-detective over
// freshly imported files and flags possible lossy-to-lossless transcodes.
package flacdetective

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/tags"
)

func init() {
	addon.Register("flacdetective", NewFlacDetectiveAddon)
}

const (
	command = "flac-detective"

	// TagVerdict and TagScore store the flac-detective result on each file,
	// matching the flexible attributes written by flac-detective's beets plugin.
	TagVerdict = "FLACDETECTIVE_VERDICT"
	TagScore   = "FLACDETECTIVE_SCORE"

	defaultSampleDuration = 30
	minSampleDuration     = 5
	maxSampleDuration     = 120
)

type FlacDetectiveAddon struct {
	deep           bool
	noWrite        bool
	sampleDuration float64
}

func NewFlacDetectiveAddon(conf string) (FlacDetectiveAddon, error) {
	a := FlacDetectiveAddon{sampleDuration: defaultSampleDuration}
	args := strings.Fields(conf)
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; arg {
		case "deep":
			a.deep = true
		case "no-write":
			a.noWrite = true
		case "sample-duration":
			i++
			if i >= len(args) {
				return FlacDetectiveAddon{}, fmt.Errorf("%q requires a value", arg)
			}
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil {
				return FlacDetectiveAddon{}, fmt.Errorf("parse sample duration: %w", err)
			}
			if v < minSampleDuration || v > maxSampleDuration {
				return FlacDetectiveAddon{}, fmt.Errorf("sample duration must be between %d and %d", minSampleDuration, maxSampleDuration)
			}
			a.sampleDuration = v
		default:
			return FlacDetectiveAddon{}, fmt.Errorf("unknown option %q", arg)
		}
	}
	return a, nil
}

func (a FlacDetectiveAddon) Check() error {
	if _, err := exec.LookPath(command); err != nil {
		return fmt.Errorf("required binary %q not found in PATH: %w", command, err)
	}
	return nil
}

func (a FlacDetectiveAddon) ProcessRelease(ctx context.Context, cover string, paths []string) error {
	analysable := slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
		return !isAnalysable(path)
	})
	if len(analysable) == 0 {
		return nil
	}

	workDir, err := os.MkdirTemp("", "wrtag-flacdetective-*")
	if err != nil {
		return fmt.Errorf("create work dir: %w", err)
	}
	defer os.RemoveAll(workDir) //nolint:errcheck

	args := []string{
		"--format", "json",
		"--no-update-check",
		"--no-cache",
		"--workers", "1",
		"--work-dir", workDir,
	}
	if a.deep {
		args = append(args, "--deep")
	}
	if a.sampleDuration != defaultSampleDuration {
		args = append(args, "--sample-duration", strconv.FormatFloat(a.sampleDuration, 'f', -1, 64))
	}
	args = append(args, analysable...)

	cmd := exec.CommandContext(ctx, command, args...) //nolint:gosec // args are only fixed options and file paths

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	slog.DebugContext(ctx, "starting subprocess", "command", cmd.Args)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run %s: %w: %s", command, err, strings.TrimSpace(stderr.String()))
	}

	var report struct {
		Results []result `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return fmt.Errorf("decode output: %w", err)
	}

	results := make(map[string]result, len(report.Results))
	for _, r := range report.Results {
		results[filepath.Clean(r.Filepath)] = r
	}

	var errs []error
	for _, path := range analysable {
		r, ok := results[filepath.Clean(path)]
		if !ok {
			slog.WarnContext(ctx, "no result from flac-detective", "path", path)
			continue
		}

		if !a.noWrite {
			t := map[string][]string{}
			t[TagVerdict] = []string{r.Verdict}
			t[TagScore] = []string{formatScore(r.Score)}
			if err := tags.WriteTags(path, t, 0); err != nil {
				errs = append(errs, fmt.Errorf("write tags %q: %w", path, err))
				continue
			}
		}

		switch r.Verdict {
		case "SUSPICIOUS", "FAKE_CERTAIN":
			slog.WarnContext(ctx,
				"possible transcode",
				"path", path,
				"verdict", r.Verdict,
				"score", r.Score,
				"reason", r.Reason,
			)
		}
	}
	return errors.Join(errs...)
}

func (a FlacDetectiveAddon) String() string {
	return fmt.Sprintf("flacdetective (deep: %t, write: %t, sample duration: %v)", a.deep, !a.noWrite, a.sampleDuration)
}

type result struct {
	Filepath string  `json:"filepath"`
	Verdict  string  `json:"verdict"`
	Score    float64 `json:"score"`
	Reason   string  `json:"reason"`
}

// isAnalysable reports whether the file is in a lossless container flac-detective
// can judge. This mirrors the beets plugin's ANALYSABLE_FORMATS.
func isAnalysable(path string) bool {
	props, err := tags.ReadProperties(path)
	if err != nil {
		return false
	}
	switch strings.ToLower(props.Format) {
	case "flac", "wav", "ape":
		return true
	case "mp4":
		return strings.EqualFold(props.InnerCodec, "alac")
	}
	return false
}

func formatScore(score float64) string {
	return strconv.FormatFloat(score, 'f', -1, 64)
}
