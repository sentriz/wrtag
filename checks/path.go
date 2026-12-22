package checks

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.senan.xyz/natcmp"
	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/tags/normtag"
)

const NamePath = "path"

// ReleaseGetter fetches a MusicBrainz release by ID.
type ReleaseGetter interface {
	GetRelease(ctx context.Context, mbid string) (*musicbrainz.Release, error)
}

// PathCheck reports files that do not match the expected path-format path.
type PathCheck struct {
	pathFormat *pathformat.Format
	releases   ReleaseGetter
	offline    bool

	mu    sync.Mutex
	cache map[string]releaseCacheEntry
}

type releaseCacheEntry struct {
	release *musicbrainz.Release
	err     error
}

// NewPathCheck returns a path-format check. When offline is true, the check
// skips MusicBrainz lookups and emits no findings.
func NewPathCheck(pathFormat *pathformat.Format, releases ReleaseGetter, offline bool) *PathCheck {
	return &PathCheck{
		pathFormat: pathFormat,
		releases:   releases,
		offline:    offline,
		cache:      map[string]releaseCacheEntry{},
	}
}

func (c *PathCheck) Name() string { return NamePath }

func (c *PathCheck) Check(ctx context.Context, subject Subject) ([]Finding, error) {
	if c.offline {
		return nil, nil
	}
	if c.pathFormat == nil {
		return nil, fmt.Errorf("no path format configured")
	}
	if len(subject.Tracks) == 0 {
		return nil, nil
	}

	mbid := ""
	for _, track := range subject.Tracks {
		if mbid = normtag.Get(track.Tags, normtag.MusicBrainzReleaseID); mbid != "" {
			break
		}
	}
	if mbid == "" {
		return nil, nil
	}

	release, err := c.getRelease(ctx, mbid)
	if err != nil {
		return []Finding{{
			Check:    c.Name(),
			Severity: SeverityError,
			Path:     subject.Dir,
			Message:  fmt.Sprintf("fetch release %s: %v", mbid, err),
			Data:     map[string]any{"musicbrainz_albumid": mbid},
		}}, nil
	}

	releases := releaseTracksForPath(release.Media)
	tracks := slices.Clone(subject.Tracks)
	slices.SortFunc(tracks, compareTracks)

	if len(tracks) != len(releases) {
		return []Finding{{
			Check:    c.Name(),
			Severity: SeverityWarning,
			Path:     subject.Dir,
			Message:  fmt.Sprintf("track count mismatch: %d local files, %d release tracks", len(tracks), len(releases)),
			Data: map[string]any{
				"local_tracks":   len(tracks),
				"release_tracks": len(releases),
			},
		}}, nil
	}

	var findings []Finding
	for i, track := range tracks {
		rt := releases[i]
		expected, err := c.pathFormat.Execute(*release, rt.media, rt.track, strings.ToLower(filepath.Ext(track.Path)))
		if err != nil {
			return nil, fmt.Errorf("execute path format: %w", err)
		}
		expected = fileutil.TrimLength(expected, 255)

		actual := filepath.Clean(track.Path)
		if expected == actual {
			continue
		}
		findings = append(findings, Finding{
			Check:    c.Name(),
			Severity: SeverityError,
			Path:     actual,
			Message:  fmt.Sprintf("expected path %q", expected),
			Data:     map[string]any{"expected": expected, "actual": actual},
		})
	}
	return findings, nil
}

func (c *PathCheck) getRelease(ctx context.Context, mbid string) (*musicbrainz.Release, error) {
	c.mu.Lock()
	if entry, ok := c.cache[mbid]; ok {
		c.mu.Unlock()
		return entry.release, entry.err
	}
	c.mu.Unlock()

	release, err := c.releases.GetRelease(ctx, mbid)

	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]releaseCacheEntry{}
	}
	c.cache[mbid] = releaseCacheEntry{release: release, err: err}
	c.mu.Unlock()
	return release, err
}

func compareTracks(a, b Track) int {
	return cmp.Or(
		natcmp.Compare(normtag.Get(a.Tags, normtag.DiscNumber), normtag.Get(b.Tags, normtag.DiscNumber)),
		natcmp.Compare(filepath.Dir(a.Path), filepath.Dir(b.Path)),
		natcmp.Compare(normtag.Get(a.Tags, normtag.TrackNumber), normtag.Get(b.Tags, normtag.TrackNumber)),
		natcmp.Compare(a.Path, b.Path),
	)
}

type releaseTrack struct {
	track musicbrainz.Track
	media musicbrainz.Media
}

func releaseTracksForPath(media []musicbrainz.Media) []releaseTrack {
	tracks := make([]releaseTrack, 0)
	for _, m := range media {
		if strings.Contains(m.Format, "DVD") || strings.Contains(m.Format, "Blu-ray") {
			// not supported for now
			continue
		}
		if m.Pregap != nil {
			tracks = append(tracks, releaseTrack{track: *m.Pregap, media: m})
		}
		for _, track := range m.Tracks {
			if track.Recording.Video {
				continue
			}
			if track.Title == "[data track]" {
				continue
			}
			tracks = append(tracks, releaseTrack{track: track, media: m})
		}
	}
	return tracks
}
