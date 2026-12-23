package checks

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/tags"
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

	mu    sync.Mutex
	cache map[string]*musicbrainz.Release
}

// NewPathCheck returns a path-format check.
func NewPathCheck(pathFormat *pathformat.Format, releases ReleaseGetter) *PathCheck {
	return &PathCheck{
		pathFormat: pathFormat,
		releases:   releases,
		cache:      map[string]*musicbrainz.Release{},
	}
}

func (c *PathCheck) Name() string { return NamePath }

func (c *PathCheck) Check(ctx context.Context, subject Subject) ([]Finding, error) {
	if c.pathFormat == nil || c.pathFormat.Root() == "" {
		return nil, errors.New("no path format configured")
	}
	if c.releases == nil {
		return nil, errors.New("no release getter configured")
	}
	if len(subject.Tracks) == 0 {
		return nil, nil
	}

	var mbids []string
	for _, track := range subject.Tracks {
		if mbid := normtag.Get(track.Tags, normtag.MusicBrainzReleaseID); mbid != "" {
			mbids = append(mbids, mbid)
		}
	}
	if len(mbids) == 0 {
		return nil, nil
	}
	slices.Sort(mbids)
	mbids = slices.Compact(mbids)
	if len(mbids) > 1 {
		return []Finding{{
			Check:    c.Name(),
			Severity: SeverityError,
			Path:     subject.Dir,
			Message:  fmt.Sprintf("inconsistent musicbrainz release ids: %s", strings.Join(mbids, ", ")),
			Data:     map[string]any{"musicbrainz_albumids": mbids},
		}}, nil
	}
	mbid := mbids[0]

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

	releases := musicbrainz.ReleaseTracks(release.Media)
	tracks := slices.Clone(subject.Tracks)
	slices.SortFunc(tracks, func(a, b Track) int {
		return tags.CompareTracks(a.Path, a.Tags, b.Path, b.Tags)
	})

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

	origDestDir, destDir, err := c.pathFormat.DestDir(release)
	if err != nil {
		return nil, fmt.Errorf("gen dest dir: %w", err)
	}

	var findings []Finding
	for i, track := range tracks {
		rt := releases[i]
		expected, err := c.pathFormat.DestPath(
			*release, rt.Media, rt.Track,
			strings.ToLower(filepath.Ext(track.Path)), origDestDir, destDir,
		)
		if err != nil {
			return nil, fmt.Errorf("execute path format: %w", err)
		}

		actual := filepath.Clean(track.Path)
		// resolve symlinks on both sides so a symlinked library root or path
		// format root does not produce a false mismatch, matching ProcessDir.
		if fileutil.ResolveSymlinks(expected) == fileutil.ResolveSymlinks(actual) {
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
	if release, ok := c.cache[mbid]; ok {
		c.mu.Unlock()
		return release, nil
	}
	c.mu.Unlock()

	release, err := c.releases.GetRelease(ctx, mbid)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]*musicbrainz.Release{}
	}
	c.cache[mbid] = release
	c.mu.Unlock()
	return release, nil
}
