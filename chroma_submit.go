package wrtag

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/chromaprint"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

const submitBatchSize = 64

// shouldSubmitChromaMatch reports whether a chroma result is eligible for
// submission: AcoustID must have completed a lookup with no match, and neither
// the source nor a previous destination must already carry an AcoustID ID or
// the same fingerprint.
func shouldSubmitChromaMatch(match chromaMatch, priorTagSets ...map[string][]string) bool {
	if match.fingerprint == "" || !match.lookupComplete || match.acoustidID != "" {
		return false
	}
	for _, priorTags := range priorTagSets {
		if priorTags == nil {
			continue
		}
		if normtag.Get(priorTags, normtag.AcoustIDID) != "" {
			return false
		}
		if normtag.Get(priorTags, normtag.AcoustIDFingerprint) == match.fingerprint {
			return false
		}
	}
	return true
}

func chromaSubmissionForImport(
	match chromaMatch, destPath string, destTags map[string][]string, priorTagSets ...map[string][]string,
) (acoustid.Submission, bool) {
	if !shouldSubmitChromaMatch(match, priorTagSets...) {
		return acoustid.Submission{}, false
	}
	// Missing properties are fine; bitrate is optional for submissions.
	props, _ := tags.ReadProperties(destPath)
	submission := submissionFromTags(destPath, destTags, match.fingerprint, match.duration, props)
	if submission.MBID == "" && (submission.Track == "" || submission.Artist == "") {
		return acoustid.Submission{}, false
	}
	return submission, true
}

func submitChromaFingerprints(ctx context.Context, cfg *Config, submissions []acoustid.Submission) {
	if len(submissions) == 0 {
		return
	}
	if cfg.AcoustIDClient.APIKey == "" || cfg.AcoustIDClient.UserAPIKey == "" {
		slog.WarnContext(ctx, "acoustid application and user api keys not configured, skipping submission", "count", len(submissions))
		return
	}
	for start := 0; start < len(submissions); start += submitBatchSize {
		end := min(start+submitBatchSize, len(submissions))
		resp, err := cfg.AcoustIDClient.Submit(ctx, submissions[start:end])
		if err != nil {
			slog.WarnContext(ctx, "submit acoustid fingerprints", "err", err)
			return
		}
		slog.InfoContext(ctx, "submitted acoustid fingerprints", "count", len(resp.Submissions))
	}
}

func submissionFromTags(
	path string, tagSet map[string][]string, fingerprint string, duration int, props tags.Properties,
) acoustid.Submission {
	return acoustid.Submission{
		Fingerprint: fingerprint,
		Duration:    duration,
		MBID:        normtag.Get(tagSet, normtag.MusicBrainzRecordingID),
		Track:       normtag.Get(tagSet, normtag.Title),
		Artist:      normtag.Get(tagSet, normtag.Artist),
		Album:       normtag.Get(tagSet, normtag.Album),
		AlbumArtist: normtag.Get(tagSet, normtag.AlbumArtist),
		Year:        leadingInt(normtag.Get(tagSet, normtag.Date)),
		TrackNo:     leadingInt(normtag.Get(tagSet, normtag.TrackNumber)),
		DiscNo:      leadingInt(normtag.Get(tagSet, normtag.DiscNumber)),
		Bitrate:     int(props.BitRate),
		FileFormat:  strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), ".")),
	}
}

func submissionForCommand(
	path string, existing map[string][]string, fingerprint string, duration int, props tags.Properties,
) acoustid.Submission {
	submission := submissionFromTags(path, existing, fingerprint, duration, props)
	if submission.MBID != "" {
		return acoustid.Submission{
			Fingerprint: fingerprint,
			Duration:    duration,
			MBID:        submission.MBID,
		}
	}
	return submission
}

func leadingInt(value string) int {
	value = strings.TrimSpace(value)
	end := 0
	for end < len(value) && value[end] >= '0' && value[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(value[:end])
	return n
}

// SubmitPaths queues fingerprints for all audio files under roots to AcoustID
// in chunks of 64, sending MUSICBRAINZ_TRACKID when present or textual metadata
// otherwise.
func SubmitPaths(ctx context.Context, client *acoustid.Client, roots []string) error {
	if client == nil {
		return acoustid.ErrMissingAPIKey
	}
	if client.APIKey == "" {
		return acoustid.ErrMissingAPIKey
	}
	if client.UserAPIKey == "" {
		return acoustid.ErrMissingUserKey
	}

	var errs []error
	var batch []acoustid.Submission
	flush := func() {
		if len(batch) == 0 {
			return
		}
		resp, err := client.Submit(ctx, batch)
		if err != nil {
			errs = append(errs, fmt.Errorf("submit acoustid fingerprints: %w", err))
		} else {
			slog.InfoContext(ctx, "submitted acoustid fingerprints", "count", len(resp.Submissions))
		}
		batch = batch[:0]
	}

	walkErr := walkAudioFiles(roots, func(path string) error {
		existing, err := tags.ReadTags(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("read tags %q: %w", path, err))
			return nil
		}
		if normtag.Get(existing, normtag.AcoustIDID) != "" {
			return nil
		}
		// Missing properties are fine; fingerprintForSubmit falls back to
		// fpcalc when the stored fingerprint needs a duration.
		props, _ := tags.ReadProperties(path)
		fingerprint, duration, err := fingerprintForSubmit(ctx, path, existing, props)
		if err != nil {
			if errors.Is(err, chromaprint.ErrEmptyFingerprint) {
				slog.DebugContext(ctx, "skip track with empty fingerprint", "path", path)
				return nil
			}
			errs = append(errs, fmt.Errorf("fingerprint %q: %w", path, err))
			return nil
		}
		batch = append(batch, submissionForCommand(path, existing, fingerprint, duration, props))
		if len(batch) >= submitBatchSize {
			flush()
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	flush()
	return errors.Join(errs...)
}

func fingerprintForSubmit(ctx context.Context, path string, existing map[string][]string, props tags.Properties) (string, int, error) {
	stored := normtag.Get(existing, normtag.AcoustIDFingerprint)
	if stored != "" {
		if props.Length > 0 {
			return stored, int(props.Length / time.Second), nil
		}
		calc, err := chromaprint.Calculate(ctx, path)
		if err != nil {
			return "", 0, err
		}
		return stored, calc.Duration, nil
	}
	calc, err := chromaprint.Calculate(ctx, path)
	if err != nil {
		return "", 0, err
	}
	return calc.Fingerprint, calc.Duration, nil
}

func walkAudioFiles(roots []string, fn func(path string) error) error {
	var errs []error
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			errs = append(errs, fmt.Errorf("stat %q: %w", root, err))
			continue
		}
		if !info.IsDir() {
			if tags.CanRead(root) {
				if err := fn(root); err != nil {
					errs = append(errs, err)
				}
			}
			continue
		}

		// WalkDir uses Lstat on the root; resolve a symlinked root directory
		// before walking it.
		walkRoot := root
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			walkRoot = resolved
		}
		err = filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !tags.CanRead(path) {
				return nil
			}
			return fn(path)
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("walk %q: %w", root, err))
		}
	}
	return errors.Join(errs...)
}
