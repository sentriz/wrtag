// Package fromfilename fills in missing tags from audio filenames before matching.
package fromfilename

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/tags/normtag"
)

func init() {
	addon.Register("fromfilename", NewFromFilenameAddon)
}

// patterns is an ordered port of beets' fromfilename patterns.
var patterns = []*regexp.Regexp{
	// track - artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.?\s*-\s*(?P<artist>.+?)\s*-\s*(?P<title>.+?)(\s*-\s*(?P<tag>.*))?$`),
	// artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<artist>.+?)\s*-\s*(?P<title>.+?)(\s*-\s*(?P<tag>.*))?$`),
	// track title
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.?[\s_-]+(?P<title>.+)$`),
	// title by artist
	regexp.MustCompile(`(?i)^(?P<title>.+) by (?P<artist>.+)$`),
	// track ...
	regexp.MustCompile(`(?i)^(track ?)?(?P<track>\d+).*$`),
	// title
	regexp.MustCompile(`(?i)^(?P<title>.+)$`),
}

type FromFilenameAddon struct{}

func NewFromFilenameAddon(conf string) (FromFilenameAddon, error) {
	for arg := range strings.FieldsSeq(conf) {
		return FromFilenameAddon{}, fmt.Errorf("unknown option %q", arg)
	}
	return FromFilenameAddon{}, nil
}

func (FromFilenameAddon) Check() error {
	return nil
}

func (FromFilenameAddon) ProcessRelease(context.Context, string, []string) error {
	return nil
}

// EnrichRelease parses release filenames and fills empty title, artist, and
// track number tags in memory. Source files are never modified.
func (FromFilenameAddon) EnrichRelease(_ context.Context, release *addon.Release) error {
	if len(release.Tracks) == 0 {
		return nil
	}

	var missingTitle bool
	for _, track := range release.Tracks {
		if badTitle(normtag.Get(track.Tags, normtag.Title)) {
			missingTitle = true
			break
		}
	}
	if !missingTitle {
		return nil
	}

	names := make([]string, 0, len(release.Tracks))
	for _, track := range release.Tracks {
		base := filepath.Base(track.SourcePath)
		names = append(names, strings.TrimSuffix(base, filepath.Ext(base)))
	}

	var aborted, partial bool
	for i, pattern := range patterns {
		matches := allMatches(pattern, names)
		if matches == nil {
			if !isTitleOnlyPattern(i) && matchesAny(pattern, names) {
				partial = true
			}
			continue
		}
		if isTitleOnlyPattern(i) && (aborted || partial) {
			return nil
		}
		if !applyMatches(release, matches) {
			aborted = true
		}
	}
	return nil
}

func (a FromFilenameAddon) String() string {
	return "fromfilename"
}

func isTitleOnlyPattern(i int) bool {
	return i == len(patterns)-1
}

func badTitle(title string) bool {
	return title == ""
}

func matchesAny(pattern *regexp.Regexp, names []string) bool {
	return slices.ContainsFunc(names, pattern.MatchString)
}

func allMatches(pattern *regexp.Regexp, names []string) []map[string]string {
	groupNames := pattern.SubexpNames()
	matches := make([]map[string]string, 0, len(names))
	for _, name := range names {
		sub := pattern.FindStringSubmatch(name)
		if sub == nil {
			return nil
		}
		m := make(map[string]string, len(groupNames))
		for i, groupName := range groupNames {
			if groupName != "" {
				m[groupName] = sub[i]
			}
		}
		if len(m) == 0 {
			return nil
		}
		matches = append(matches, m)
	}
	return matches
}

func applyMatches(release *addon.Release, matches []map[string]string) bool {
	first := matches[0]
	_, hasTrack := first["track"]
	artist, hasArtist := first["artist"]
	title, hasTitle := first["title"]

	var artistValue, titleField string
	switch {
	case hasArtist && hasTitle:
		if equalField(matches, "artist") {
			artistValue = artist
			titleField = "title"
		} else if equalField(matches, "title") {
			artistValue = title
			titleField = "artist"
		} else {
			return false
		}
	case hasTitle:
		titleField = "title"
	}

	for i := range release.Tracks {
		track := &release.Tracks[i]
		if track.Tags == nil {
			track.Tags = map[string][]string{}
		}
		if artistValue != "" && normtag.Get(track.Tags, normtag.Artist) == "" {
			normtag.Set(track.Tags, normtag.Artist, artistValue)
		}
		if titleField != "" && badTitle(normtag.Get(track.Tags, normtag.Title)) {
			normtag.Set(track.Tags, normtag.Title, matches[i][titleField])
		}
		if hasTrack && normtag.Get(track.Tags, normtag.TrackNumber) == "" {
			if n, err := strconv.Atoi(matches[i]["track"]); err == nil {
				normtag.Set(track.Tags, normtag.TrackNumber, strconv.Itoa(n))
			}
		}
	}
	return true
}

func equalField(matches []map[string]string, field string) bool {
	for _, m := range matches[1:] {
		if m[field] != matches[0][field] {
			return false
		}
	}
	return true
}
