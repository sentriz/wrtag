package wrtag

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.senan.xyz/wrtag/tags/normtag"
)

// fromFilenamePatterns is an ordered list of filename patterns inspired by
// beets' fromfilename plugin. More specific patterns come first: the track -
// artist - title and track artist - title patterns run before track title so a
// numbered filename like "01 - Song One" isn't parsed as an artist, and
// track title runs before artist - title so "01 - Song One" isn't parsed as
// artist "01".
var fromFilenamePatterns = []*regexp.Regexp{
	// track - artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.?\s*-\s*(?P<artist>.+?)\s*-\s*(?P<title>.+?)(\s*-\s*(?P<tag>.*))?$`),
	// track artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.?\s+(?P<artist>.+?)\s+-\s+(?P<title>.+?)(\s+-\s+(?P<tag>.*))?$`),
	// track.total artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.\d+\s+(?P<artist>.+?)\s+-\s+(?P<title>.+?)(?:\s+-\s+(?P<tag>.*))?$`),
	// track.total title
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.\d+\s+(?P<title>.+)$`),
	// track title
	regexp.MustCompile(`(?i)^(?P<track>\d+)\.?[\s_-]+(?P<title>.+)$`),
	// artist - title [- tag]
	regexp.MustCompile(`(?i)^(?P<artist>.+?)\s*-\s*(?P<title>.+?)(\s*-\s*(?P<tag>.*))?$`),
	// title by artist
	regexp.MustCompile(`(?i)^(?P<title>.+) by (?P<artist>.+)$`),
	// track ...
	regexp.MustCompile(`(?i)^(track ?)?(?P<track>\d+).*$`),
	// title
	regexp.MustCompile(`(?i)^(?P<title>.+)$`),
}

// enrichFromFilename fills missing title, artist, and track number tags from
// audio filenames. It only runs when at least one track has no title, applies
// one consistent filename pattern to the whole release, and never overwrites
// existing tags. It only modifies tags in memory; source files are never
// written to.
func enrichFromFilename(pathTags []PathTags) {
	if len(pathTags) == 0 {
		return
	}

	var missingTitle bool
	for _, pt := range pathTags {
		if badTitle(normtag.Get(pt.Tags, normtag.Title)) {
			missingTitle = true
			break
		}
	}
	if !missingTitle {
		return
	}

	names := make([]string, 0, len(pathTags))
	for _, pt := range pathTags {
		base := filepath.Base(pt.Path)
		names = append(names, strings.TrimSuffix(base, filepath.Ext(base)))
	}

	var partial bool
	for i, pattern := range fromFilenamePatterns {
		titleOnly := i == len(fromFilenamePatterns)-1

		matches := filenameMatches(pattern, names)
		if matches == nil {
			if !titleOnly && slices.ContainsFunc(names, pattern.MatchString) {
				partial = true
			}
			continue
		}
		if titleOnly && partial {
			return
		}

		hasName, ok := applyFilenameMatches(pathTags, matches)
		if !ok {
			return
		}
		if titleOnly {
			return
		}
		if hasName {
			return
		}
	}
}

func badTitle(title string) bool {
	return title == ""
}

func filenameMatches(pattern *regexp.Regexp, names []string) []map[string]string {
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

// applyFilenameMatches applies parsed fields to any missing tags and reports
// whether the pattern yielded a title or artist. It returns ok=false when both
// the artist and title fields vary, meaning the pattern is ambiguous.
func applyFilenameMatches(pathTags []PathTags, matches []map[string]string) (hasName, ok bool) {
	first := matches[0]
	_, hasTrack := first["track"]
	artist, hasArtist := first["artist"]
	title, hasTitle := first["title"]

	var artistValue, titleField string
	switch {
	case hasArtist && hasTitle:
		switch {
		case equalFilenameField(matches, "artist"):
			artistValue = artist
			titleField = "title"
		case equalFilenameField(matches, "title"):
			artistValue = title
			titleField = "artist"
		default:
			return false, false
		}
		hasName = true
	case hasArtist:
		artistValue = artist
		hasName = true
	case hasTitle:
		titleField = "title"
		hasName = true
	}

	for i := range pathTags {
		pt := &pathTags[i]
		if pt.Tags == nil {
			pt.Tags = map[string][]string{}
		}
		if artistValue != "" && normtag.Get(pt.Tags, normtag.Artist) == "" {
			normtag.Set(pt.Tags, normtag.Artist, artistValue)
		}
		if titleField != "" && badTitle(normtag.Get(pt.Tags, normtag.Title)) {
			normtag.Set(pt.Tags, normtag.Title, matches[i][titleField])
		}
		if hasTrack && normtag.Get(pt.Tags, normtag.TrackNumber) == "" {
			if n, err := strconv.Atoi(matches[i]["track"]); err == nil {
				normtag.Set(pt.Tags, normtag.TrackNumber, strconv.Itoa(n))
			}
		}
	}
	return hasName, true
}

func equalFilenameField(matches []map[string]string, field string) bool {
	for _, m := range matches[1:] {
		if m[field] != matches[0][field] {
			return false
		}
	}
	return true
}
