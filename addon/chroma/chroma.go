// Package chroma provides an AcoustID/Chromaprint addon for supplying
// fingerprint-based MusicBrainz candidates and writing AcoustID tags.
package chroma

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"go.senan.xyz/wrtag/acoustid"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/chromaprint"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

const (
	scoreThreshold         = 0.5
	commonReleaseThreshold = 0.6
	maxCandidateReleases   = 5
	lookupMeta             = "recordings releases"
)

func init() {
	addon.Register("chroma", NewChromaAddon)
}

type trackMatch struct {
	fingerprint  string
	acoustidID   string
	recordingIDs []string
	releaseIDs   []string
}

type ChromaAddon struct {
	client *acoustid.Client

	mu    sync.Mutex
	cache map[string]trackMatch
}

func NewChromaAddon(conf string) (*ChromaAddon, error) {
	for arg := range strings.FieldsSeq(conf) {
		return nil, fmt.Errorf("unknown option %q", arg)
	}
	return &ChromaAddon{
		client: &acoustid.Client{
			BaseURL:    acoustid.DefaultBaseURL,
			HTTPClient: &http.Client{Timeout: 30 * time.Second},
		},
		cache: map[string]trackMatch{},
	}, nil
}

func (c *ChromaAddon) Check() error {
	return chromaprint.Check()
}

func (c *ChromaAddon) Configure(config addon.Config) {
	c.client.APIKey = config.AcoustIDAPIKey
}

func (c *ChromaAddon) String() string {
	return "chroma"
}

func (c *ChromaAddon) ProcessRelease(ctx context.Context, cover string, paths []string) error {
	release := &addon.Release{Tracks: make([]addon.Track, 0, len(paths))}
	for _, path := range paths {
		release.Tracks = append(release.Tracks, addon.Track{SourcePath: path, DestPath: path})
	}
	return c.ProcessReleaseContext(ctx, release, cover)
}

// CandidateReleases fingerprints each source track, looks up AcoustID
// recordings and releases, and returns MusicBrainz releases shared by more than
// 60% of tracks.
func (c *ChromaAddon) CandidateReleases(
	ctx context.Context, release *addon.Release, _ musicbrainz.ReleaseQuery, mbClient *musicbrainz.MBClient,
) ([]addon.Candidate, error) {
	if len(release.Tracks) == 0 || mbClient == nil {
		return nil, nil
	}

	matches := make([]trackMatch, len(release.Tracks))
	for i, track := range release.Tracks {
		match, err := c.matchTrack(ctx, track.SourcePath)
		if err != nil {
			slog.WarnContext(ctx, "fingerprint track", "path", track.SourcePath, "err", err)
			continue
		}
		matches[i] = match
	}

	releaseIDs := consensusReleaseIDs(matches, commonReleaseThreshold, maxCandidateReleases)
	if len(releaseIDs) == 0 {
		return nil, nil
	}

	recordingIDs := make([][]string, len(matches))
	for i, match := range matches {
		recordingIDs[i] = match.recordingIDs
	}

	var candidates []addon.Candidate
	for _, releaseID := range releaseIDs {
		mbRelease, err := mbClient.GetRelease(ctx, releaseID)
		if err != nil {
			slog.WarnContext(ctx, "fetch musicbrainz candidate", "release_id", releaseID, "err", err)
			continue
		}
		candidates = append(candidates, addon.Candidate{
			Release:           mbRelease,
			TrackRecordingIDs: recordingIDs,
		})
	}
	return candidates, nil
}

// ProcessReleaseContext writes the fingerprint and AcoustID ID tags to the
// destination files, reusing fingerprints from matching when available.
func (c *ChromaAddon) ProcessReleaseContext(ctx context.Context, release *addon.Release, _ string) error {
	var errs []error
	for _, track := range release.Tracks {
		if track.DestPath == "" {
			continue
		}
		sourcePath := track.SourcePath
		if sourcePath == "" {
			sourcePath = track.DestPath
		}

		match, ok := c.cachedMatch(sourcePath)
		if !ok {
			var err error
			match, err = c.matchTrack(ctx, sourcePath)
			if err != nil {
				errs = append(errs, fmt.Errorf("fingerprint %q: %w", sourcePath, err))
				continue
			}
		}
		if match.fingerprint == "" {
			continue
		}

		newTags := map[string][]string{}
		normtag.Set(newTags, normtag.AcoustIDFingerprint, match.fingerprint)
		if match.acoustidID != "" {
			normtag.Set(newTags, normtag.AcoustIDID, match.acoustidID)
		}
		if err := tags.WriteTags(track.DestPath, newTags, 0); err != nil {
			errs = append(errs, fmt.Errorf("write acoustid tags %q: %w", track.DestPath, err))
		}
	}
	return errors.Join(errs...)
}

func (c *ChromaAddon) matchTrack(ctx context.Context, path string) (trackMatch, error) {
	if match, ok := c.cachedMatch(path); ok {
		return match, nil
	}

	fp, err := chromaprint.Calculate(ctx, path)
	if err != nil {
		return trackMatch{}, fmt.Errorf("calculate fingerprint: %w", err)
	}
	match := trackMatch{
		fingerprint: fp.Fingerprint,
	}
	c.storeMatch(path, match)

	if c.client == nil || c.client.APIKey == "" {
		slog.WarnContext(ctx, "acoustid api key not configured, skipping lookup", "path", path)
		return match, nil
	}
	resp, err := c.client.Lookup(ctx, fp.Fingerprint, fp.Duration, lookupMeta)
	if err != nil {
		slog.WarnContext(ctx, "lookup acoustid", "path", path, "err", err)
		return match, nil
	}

	var best *acoustid.LookupResult
	for i := range resp.Results {
		result := &resp.Results[i]
		if result.Score < scoreThreshold {
			continue
		}
		if best == nil || result.Score > best.Score {
			best = result
		}
	}
	if best == nil {
		slog.DebugContext(ctx, "no acoustid result above threshold", "path", path)
		return match, nil
	}

	match.acoustidID = best.ID
	for _, recording := range best.Recordings {
		if recording.ID != "" && !slices.Contains(match.recordingIDs, recording.ID) {
			match.recordingIDs = append(match.recordingIDs, recording.ID)
		}
		for _, release := range recording.Releases {
			if release.ID != "" && !slices.Contains(match.releaseIDs, release.ID) {
				match.releaseIDs = append(match.releaseIDs, release.ID)
			}
		}
	}
	c.storeMatch(path, match)
	return match, nil
}

func (c *ChromaAddon) cachedMatch(path string) (trackMatch, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	match, ok := c.cache[path]
	return match, ok
}

func (c *ChromaAddon) storeMatch(path string, match trackMatch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string]trackMatch{}
	}
	c.cache[path] = match
}

func consensusReleaseIDs(matches []trackMatch, threshold float64, limit int) []string {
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
