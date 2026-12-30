package wrtag

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"golang.org/x/sync/errgroup"

	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/chromaprint"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags/normtag"
)

const (
	chromaScoreThreshold         = 0.5
	chromaCommonReleaseThreshold = 0.6
	chromaMaxCandidateReleases   = 5
	chromaLookupMeta             = "recordings releases"
	chromaRecordingIDWeight      = 10
	// chromaMaxWorkers bounds concurrent fpcalc processes and AcoustID lookups.
	// The client rate limiter still serializes AcoustID requests within this bound.
	chromaMaxWorkers = 4
)

// chromaMatch holds the fingerprint and successful AcoustID lookup result for
// one source track. A failed lookup keeps the fingerprint but leaves the
// AcoustID fields empty. Results are scoped to a single ProcessDir call and
// never cached across calls.
type chromaMatch struct {
	fingerprint    string
	duration       int
	acoustidID     string
	recordingIDs   []string
	releaseIDs     []string
	lookupComplete bool
}

// matchChromaTracks fingerprints each source track and looks up its AcoustID
// metadata using a bounded worker pool. Results keep the same order as
// pathTags. Errors warn and leave that track without a lookup result so normal
// tag-based matching can continue.
func matchChromaTracks(ctx context.Context, cfg *Config, pathTags []PathTags) []chromaMatch {
	matches := make([]chromaMatch, len(pathTags))
	if len(pathTags) == 0 {
		return matches
	}

	if cfg.AcoustIDClient.APIKey == "" {
		slog.WarnContext(ctx, "acoustid api key not configured, skipping chroma matching")
		return matches
	}
	if err := chromaprint.Check(); err != nil {
		slog.WarnContext(ctx, "fpcalc unavailable, skipping chroma matching", "err", err)
		return matches
	}

	var grp errgroup.Group
	grp.SetLimit(chromaMaxWorkers)
	for i, pt := range pathTags {
		grp.Go(func() error {
			fp, err := chromaprint.Calculate(ctx, pt.Path)
			if err != nil {
				if errors.Is(err, chromaprint.ErrEmptyFingerprint) {
					slog.DebugContext(ctx, "skip track with empty fingerprint", "path", pt.Path)
					return nil
				}
				slog.WarnContext(ctx, "fingerprint track", "path", pt.Path, "err", err)
				return nil
			}

			match := chromaMatch{fingerprint: fp.Fingerprint, duration: fp.Duration}
			resp, err := cfg.AcoustIDClient.Lookup(ctx, fp.Fingerprint, fp.Duration, chromaLookupMeta)
			if err != nil {
				slog.WarnContext(ctx, "lookup acoustid", "path", pt.Path, "err", err)
			} else {
				match.lookupComplete = true
				applyChromaLookupResult(&match, resp.Results)
			}
			matches[i] = match
			return nil
		})
	}
	_ = grp.Wait() // tasks only warn and always return nil

	return matches
}

func applyChromaLookupResult(match *chromaMatch, results []acoustid.LookupResult) {
	var best *acoustid.LookupResult
	for i := range results {
		result := &results[i]
		if result.Score < chromaScoreThreshold {
			continue
		}
		if best == nil || result.Score > best.Score {
			best = result
		}
		for _, recording := range result.Recordings {
			if recording.ID != "" && !slices.Contains(match.recordingIDs, recording.ID) {
				match.recordingIDs = append(match.recordingIDs, recording.ID)
			}
			for _, release := range recording.Releases {
				if release.ID != "" && !slices.Contains(match.releaseIDs, release.ID) {
					match.releaseIDs = append(match.releaseIDs, release.ID)
				}
			}
		}
	}
	if best == nil {
		return
	}

	match.acoustidID = best.ID
}

type releaseCandidate struct {
	release           *musicbrainz.Release
	trackRecordingIDs [][]string
}

// chromaCandidates fetches up to five MusicBrainz releases that appear in more
// than 60% of the release's tracks according to AcoustID.
func chromaCandidates(ctx context.Context, cfg *Config, matches []chromaMatch) []releaseCandidate {
	releaseIDs := consensusReleaseIDs(matches, chromaCommonReleaseThreshold, chromaMaxCandidateReleases)
	if len(releaseIDs) == 0 {
		return nil
	}

	recordingIDs := mapFunc(matches, func(_ int, match chromaMatch) []string { return match.recordingIDs })

	candidates := make([]releaseCandidate, 0, len(releaseIDs))
	for _, releaseID := range releaseIDs {
		release, err := cfg.MusicBrainzClient.GetRelease(ctx, releaseID)
		if err != nil {
			slog.WarnContext(ctx, "fetch musicbrainz candidate", "release_id", releaseID, "err", err)
			continue
		}
		tracks := releaseTracks(release.Media)
		if len(tracks) != len(matches) {
			slog.DebugContext(ctx, "skip chroma candidate with mismatched track count", "release_id", releaseID, "local_tracks", len(matches), "release_tracks", len(tracks))
			continue
		}
		candidates = append(candidates, releaseCandidate{
			release:           release,
			trackRecordingIDs: recordingIDs,
		})
	}
	return candidates
}

func consensusReleaseIDs(matches []chromaMatch, threshold float64, limit int) []string {
	if len(matches) == 0 || limit <= 0 {
		return nil
	}

	var order []string
	counts := map[string]int{}
	for _, match := range matches {
		for _, releaseID := range match.releaseIDs {
			if _, ok := counts[releaseID]; !ok {
				order = append(order, releaseID)
			}
			counts[releaseID]++
		}
	}

	var releaseIDs []string
	for _, releaseID := range order {
		if float64(counts[releaseID])/float64(len(matches)) > threshold {
			releaseIDs = append(releaseIDs, releaseID)
			if len(releaseIDs) == limit {
				break
			}
		}
	}
	return releaseIDs
}

func mergeCandidates(candidates []releaseCandidate) []releaseCandidate {
	var merged []releaseCandidate
	byRelease := map[string]int{}
	for _, candidate := range candidates {
		if candidate.release == nil {
			continue
		}
		if i, ok := byRelease[candidate.release.ID]; ok {
			merged[i].trackRecordingIDs = mergeTrackRecordingIDs(merged[i].trackRecordingIDs, candidate.trackRecordingIDs)
			continue
		}
		byRelease[candidate.release.ID] = len(merged)
		merged = append(merged, candidate)
	}
	return merged
}

// attachTrackRecordingIDs gives every candidate the local per-track AcoustID
// recording IDs so tag-matched and pinned candidates are scored the same way.
func attachTrackRecordingIDs(candidates []releaseCandidate, matches []chromaMatch) {
	recordingIDs := mapFunc(matches, func(_ int, match chromaMatch) []string { return match.recordingIDs })
	for i := range candidates {
		candidates[i].trackRecordingIDs = mergeTrackRecordingIDs(candidates[i].trackRecordingIDs, recordingIDs)
	}
}

func mergeTrackRecordingIDs(a, b [][]string) [][]string {
	if len(b) == 0 {
		return a
	}
	if len(a) == 0 {
		return b
	}

	merged := make([][]string, max(len(a), len(b)))
	for i := range merged {
		var ids []string
		if i < len(a) {
			ids = append(ids, a[i]...)
		}
		if i < len(b) {
			for _, id := range b[i] {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		merged[i] = ids
	}
	return merged
}

// selectReleaseCandidate picks the best-scoring candidate, preferring one whose
// track count matches the local release so an incompatible higher-scoring
// candidate cannot mask a compatible one.
func selectReleaseCandidate(weights DiffWeights, candidates []releaseCandidate, pathTags []PathTags) (*musicbrainz.Release, []releaseTrack, float64, []Diff) {
	tagsOnly := mapFunc(pathTags, func(_ int, pt PathTags) map[string][]string { return pt.Tags })
	var (
		release         *musicbrainz.Release
		selectedTracks  []releaseTrack
		selectedCountOK bool
		score           float64
		diff            []Diff
	)
	for _, candidate := range candidates {
		if candidate.release == nil {
			continue
		}
		candidateTracks := releaseTracks(candidate.release.Media)
		countOK := len(candidateTracks) == len(pathTags)
		tracksOnly := mapFunc(candidateTracks, func(_ int, tm releaseTrack) musicbrainz.Track { return tm.track })
		candidateScore, candidateDiff := diffRelease(weights, candidate.release, tracksOnly, tagsOnly, candidate.trackRecordingIDs)
		if release == nil || (countOK && !selectedCountOK) || (countOK == selectedCountOK && candidateScore > score) {
			release, selectedTracks, score, diff = candidate.release, candidateTracks, candidateScore, candidateDiff
			selectedCountOK = countOK
		}
	}
	return release, selectedTracks, score, diff
}

// diffRelease scores a release like DiffRelease, blending in the fraction of
// local tracks whose AcoustID recording IDs appear among the candidate
// release's recordings. Matching is order-independent so reordered tracks or
// candidate releases with extra tracks do not misalign the comparison; exact
// track-count compatibility is still checked separately by the caller.
func diffRelease(
	weights DiffWeights, release *musicbrainz.Release, tracks []musicbrainz.Track,
	tagFiles []map[string][]string, trackRecordingIDs [][]string,
) (float64, []Diff) {
	score, diffs := DiffRelease(weights, release, tracks, tagFiles)

	var candidateRecordingIDs []string
	for _, track := range tracks {
		if recordingID := track.Recording.ID; recordingID != "" {
			candidateRecordingIDs = append(candidateRecordingIDs, recordingID)
		}
	}
	if len(candidateRecordingIDs) == 0 {
		return score, diffs
	}

	var compared, matched int
	for _, recordingIDs := range trackRecordingIDs {
		if len(recordingIDs) == 0 {
			continue
		}
		compared++
		if slices.ContainsFunc(candidateRecordingIDs, func(id string) bool { return slices.Contains(recordingIDs, id) }) {
			matched++
		}
	}
	if compared == 0 {
		return score, diffs
	}

	idScore := 100 * float64(matched) / float64(compared)
	score = (score + idScore*chromaRecordingIDWeight) / (1 + chromaRecordingIDWeight)
	return score, diffs
}

// applyChromaTags writes a successful fingerprint and lookup result onto the
// destination tags. A failed lookup leaves destination tags untouched so a
// later import retries the lookup (and can submit an unknown fingerprint).
func applyChromaTags(dest map[string][]string, match chromaMatch) {
	if !match.lookupComplete {
		return
	}
	if match.fingerprint != "" {
		normtag.Set(dest, normtag.AcoustIDFingerprint, match.fingerprint)
	}
	if match.acoustidID != "" {
		normtag.Set(dest, normtag.AcoustIDID, match.acoustidID)
	}
}
