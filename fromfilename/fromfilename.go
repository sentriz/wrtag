// Package fromfilename provides conservative, in-memory tag enrichment from
// audio filenames and release directories. It never writes audio files, only
// fills tags that are missing, and returns without guessing when filenames are
// inconsistent or ambiguous.
package fromfilename

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.senan.xyz/wrtag/tags/normtag"
)

const (
	groupTrack  = "track"
	groupArtist = "artist"
	groupTitle  = "title"

	minTrackNumber = 1
	maxTrackNumber = 999
	// dash matches the common hyphen/en/em dash punctuation family plus the
	// Unicode minus sign, so downloaded filenames using typographic dashes
	// parse the same as ASCII ones.
	dash = `[\p{Pd}\x{2212}]`
)

// Track associates a file path with its normalized tags. Enrichment helpers
// modify Tags in place. Callers should provide a non-nil Tags map.
type Track struct {
	Path string
	Tags map[string][]string
}

// Config configures filename pattern matching.
type Config struct {
	// Patterns is an ordered list of filename patterns, most specific first.
	// A pattern must capture at least one named group from track, artist, or
	// title, and the last pattern should be a catch-all title fallback. When
	// Patterns is empty, the built-in patterns are used.
	Patterns []*regexp.Regexp
}

var (
	titleByArtistPattern = regexp.MustCompile(`(?i)^(?P<title>.+) by (?P<artist>.+)$`)

	defaultPatterns = []*regexp.Regexp{
		// track - artist - title
		regexp.MustCompile(`(?i)^(?P<track>\d+)\.?\s*` + dash + `\s*(?P<artist>.+?)\s*` + dash + `\s*(?P<title>.+)$`),
		// track artist - title
		regexp.MustCompile(`(?i)^(?P<track>\d+)\.?\s+(?P<artist>.+?)\s+` + dash + `\s+(?P<title>.+)$`),
		// track.total artist - title
		regexp.MustCompile(`(?i)^(?P<track>\d+)\.\d+\s+(?P<artist>.+?)\s+` + dash + `\s+(?P<title>.+)$`),
		// track.total title
		regexp.MustCompile(`(?i)^(?P<track>\d+)\.\d+\s+(?P<title>.+)$`),
		// track title (requires an explicit separator, or a dot followed by
		// whitespace, so digit-leading titles such as "99 Luftballons" stay
		// titles and "01.21 Title" is not mistaken for "01. Title")
		regexp.MustCompile(`(?i)^(?P<track>\d+)(?:\.?\s*(?:` + dash + `|_)\s*|\.\s+)(?P<title>.+)$`),
		// artist - title
		regexp.MustCompile(`(?i)^(?P<artist>.+?)\s*` + dash + `\s*(?P<title>.+)$`),
		// title by artist, only trusted across multiple files
		titleByArtistPattern,
		// bounded track prefix forms: NN, trackNN, track NN, track-NN, track_NN
		regexp.MustCompile(`(?i)^(?:track[\s_\p{Pd}\x{2212}]?)?(?P<track>\d+)$`),
		// title
		regexp.MustCompile(`(?i)^(?P<title>.+)$`),
	}
)

// DefaultConfig returns the built-in filename patterns.
func DefaultConfig() Config {
	return Config{Patterns: slices.Clone(defaultPatterns)}
}

// CompilePattern compiles a custom filename pattern expression and validates
// that it has at least one named capture group used by enrichment.
func CompilePattern(expr string) (*regexp.Regexp, error) {
	pattern, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("compile pattern: %w", err)
	}
	if !hasRecognisedGroups(pattern) {
		return nil, fmt.Errorf("pattern %q must capture a named track, artist, or title group", expr)
	}
	return pattern, nil
}

// CompilePatterns compiles custom filename pattern expressions in order.
func CompilePatterns(exprs []string) ([]*regexp.Regexp, error) {
	patterns := make([]*regexp.Regexp, 0, len(exprs))
	for _, expr := range exprs {
		pattern, err := CompilePattern(expr)
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, pattern)
	}
	return patterns, nil
}

func hasNameGroups(pattern *regexp.Regexp) bool {
	for _, name := range pattern.SubexpNames() {
		if name == groupArtist || name == groupTitle {
			return true
		}
	}
	return false
}

func hasRecognisedGroups(pattern *regexp.Regexp) bool {
	for _, name := range pattern.SubexpNames() {
		switch name {
		case groupTrack, groupArtist, groupTitle:
			return true
		}
	}
	return false
}

// EnrichFromFilename fills missing title, artist, and track number tags from
// audio filenames. It only runs when at least one track has no title, applies
// one consistent filename pattern to the whole release, and never overwrites
// existing tags. It only modifies tags in memory; source files are never
// written to.
func EnrichFromFilename(tracks []Track, cfg Config) {
	if len(tracks) == 0 {
		return
	}
	if len(cfg.Patterns) == 0 {
		cfg = DefaultConfig()
	}

	var missingTitle bool
	for _, track := range tracks {
		if badTitle(normtag.Get(track.Tags, normtag.Title)) {
			missingTitle = true
			break
		}
	}
	if !missingTitle {
		return
	}

	names := make([]string, 0, len(tracks))
	for _, track := range tracks {
		base := filepath.Base(track.Path)
		names = append(names, strings.TrimSuffix(base, filepath.Ext(base)))
	}

	var partial bool
	for i, pattern := range cfg.Patterns {
		titleOnly := i == len(cfg.Patterns)-1

		matches := filenameMatches(pattern, names)
		if matches == nil {
			if !titleOnly && slices.ContainsFunc(names, func(name string) bool {
				return patternMatchesValidFilename(pattern, name)
			}) {
				partial = true
			}
			continue
		}
		if pattern == titleByArtistPattern && (len(matches) < 2 || !equalFilenameField(matches, groupArtist)) {
			continue
		}
		if titleOnly && partial {
			return
		}

		hasName, ok := applyFilenameMatches(tracks, matches)
		if !ok {
			return
		}
		if titleOnly {
			return
		}
		if hasName {
			return
		}
		if !hasNameGroups(pattern) {
			// A track-only bounded prefix matched every file (for example
			// track01/track-02). Fill the title from the filename stem just
			// as the title fallback would, without letting later more
			// ambiguous patterns reinterpret the track prefix as an artist.
			for i := range tracks {
				if badTitle(normtag.Get(tracks[i].Tags, normtag.Title)) {
					normtag.Set(tracks[i].Tags, normtag.Title, names[i])
				}
			}
			return
		}
	}
}

// TrackNumbers extracts a consistent track number from filenames when one
// numbered pattern matches every track. Track numbers must be 1..999 and
// unique within each (disc, directory). Repeated numbers across known discs in
// one directory are allowed, while duplicate numbers involving unknown disc
// numbers stay ambiguous and are rejected. It returns false when filenames
// have no unambiguous numbered pattern.
func TrackNumbers(tracks []Track, cfg Config) (map[string]string, bool) {
	if len(tracks) == 0 {
		return nil, false
	}
	if len(cfg.Patterns) == 0 {
		cfg = DefaultConfig()
	}
	names := make([]string, len(tracks))
	for i, track := range tracks {
		base := filepath.Base(track.Path)
		names[i] = strings.TrimSuffix(base, filepath.Ext(base))
	}

	for _, pattern := range cfg.Patterns {
		if !slices.Contains(pattern.SubexpNames(), groupTrack) {
			continue
		}
		matches := filenameMatches(pattern, names)
		if matches == nil {
			continue
		}
		tracksByPath := make(map[string]string, len(tracks))
		type trackKey struct{ disc, dir, num string }
		seen := map[trackKey]struct{}{}
		type dirNumber struct{ dir, num string }
		dirNumberDisc := map[dirNumber]string{}
		valid := true
		for i, m := range matches {
			num, ok := parseTrackNumber(m[groupTrack])
			if !ok {
				valid = false
				break
			}
			dir := filepath.Dir(tracks[i].Path)
			disc := normtag.Get(tracks[i].Tags, normtag.DiscNumber)
			key := trackKey{disc: disc, dir: dir, num: num}
			if _, dup := seen[key]; dup {
				valid = false
				break
			}
			seen[key] = struct{}{}
			dn := dirNumber{dir: dir, num: num}
			if prevDisc, exists := dirNumberDisc[dn]; exists {
				// A duplicate filename number in one directory is only safe
				// when every copy carries a known disc number. Otherwise the
				// missing disc could still belong to the same disc and sort
				// before the known ones.
				if prevDisc == "" || disc == "" {
					valid = false
					break
				}
			} else {
				dirNumberDisc[dn] = disc
			}
			tracksByPath[tracks[i].Path] = num
		}
		if valid {
			return tracksByPath, true
		}
	}
	return nil, false
}

var discNumberSuffixPattern = regexp.MustCompile(`(?i)^(.+?)\s*\(\s*(?:disc|disk|cd)\s*(\d+)\s*\)\s*$`)

// InferDiscNumbers fills missing disc numbers from album tags of the form
// "<base> (disc N)" (also accepting disk/CD, case-insensitively). It only
// infers when a sibling track in the same release shares the album base or
// already carries a real disc number, so lone tracks and unrelated album
// titles are left alone. Existing disc numbers are never overwritten and
// source files are never modified.
func InferDiscNumbers(tracks []Track) {
	if len(tracks) < 2 {
		return
	}
	for i := range tracks {
		if normtag.Get(tracks[i].Tags, normtag.DiscNumber) != "" {
			continue
		}
		base, disc, ok := parseAlbumDiscSuffix(normtag.Get(tracks[i].Tags, normtag.Album))
		if !ok {
			continue
		}
		if !hasDiscSiblingEvidence(tracks, i, base, disc) {
			continue
		}
		setMissingTag(&tracks[i], normtag.DiscNumber, disc)
	}
}

func parseAlbumDiscSuffix(album string) (base, disc string, ok bool) {
	matches := discNumberSuffixPattern.FindStringSubmatch(album)
	if matches == nil {
		return "", "", false
	}
	base = strings.TrimSpace(matches[1])
	if base == "" {
		return "", "", false
	}
	disc, ok = parseTrackNumber(matches[2])
	if !ok {
		return "", "", false
	}
	return base, disc, true
}

func hasDiscSiblingEvidence(tracks []Track, index int, base, disc string) bool {
	for j := range tracks {
		if j == index {
			continue
		}
		if normtag.Get(tracks[j].Tags, normtag.DiscNumber) != "" {
			return true
		}
		siblingAlbum := strings.TrimSpace(normtag.Get(tracks[j].Tags, normtag.Album))
		if strings.EqualFold(siblingAlbum, base) {
			return true
		}
		if siblingBase, siblingDisc, ok := parseAlbumDiscSuffix(siblingAlbum); ok &&
			strings.EqualFold(siblingBase, base) && siblingDisc != disc {
			return true
		}
	}
	return false
}

var releaseDirPattern = regexp.MustCompile(`^\((\d{1,4})\)\s+(.+)$`)

// EnrichFromPath fills missing release-level tags from the enclosing directory
// layout. It recognises the layout produced by the default path format,
// <AlbumArtist>/(<Year>) <Album>, relative to pathRoot. Artist and album artist
// are only inferred when srcDir is exactly two components below pathRoot;
// source directories outside pathRoot or with extra intermediate directories
// only fill album and year from the release directory name. Only missing tags
// are filled and source files are never modified.
func EnrichFromPath(srcDir, pathRoot string, tracks []Track) {
	if len(tracks) == 0 {
		return
	}

	artistDir, albumDir, ok := releasePathDirs(srcDir, pathRoot)
	if !ok {
		return
	}
	matches := releaseDirPattern.FindStringSubmatch(albumDir)
	if matches == nil {
		return
	}

	year, album := matches[1], matches[2]

	for i := range tracks {
		track := &tracks[i]
		setMissingTag(track, normtag.Album, album)
		if artistDir != "" {
			setMissingTag(track, normtag.AlbumArtist, artistDir)
			if isSingleArtist(artistDir) {
				setMissingTag(track, normtag.Artist, artistDir)
			}
		}
		if len(year) == 4 {
			setMissingTag(track, normtag.Date, year)
		}
	}
}

func releasePathDirs(srcDir, pathRoot string) (artist, album string, ok bool) {
	dir := filepath.Clean(srcDir)
	if pathRoot != "" {
		root := filepath.Clean(pathRoot)
		if rel, err := filepath.Rel(root, dir); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			parts := strings.Split(rel, string(filepath.Separator))
			album = parts[len(parts)-1]
			if len(parts) == 2 {
				artist = parts[0]
			}
			return artist, album, album != ""
		}
	}
	album = filepath.Base(dir)
	if album == "." || album == string(filepath.Separator) {
		return "", "", false
	}
	return "", album, true
}

func setMissingTag(track *Track, field, value string) {
	if value == "" || normtag.Get(track.Tags, field) != "" {
		return
	}
	if track.Tags == nil {
		track.Tags = map[string][]string{}
	}
	normtag.Set(track.Tags, field, value)
}

func isVariousArtist(artist string) bool {
	switch strings.ToLower(strings.TrimSpace(artist)) {
	case "various artists", "v/a", "v_a", "va":
		return true
	default:
		return false
	}
}

func isSingleArtist(artist string) bool {
	return !isVariousArtist(artist) && !strings.Contains(artist, ";")
}

func badTitle(title string) bool {
	return title == ""
}

func parseTrackNumber(raw string) (string, bool) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < minTrackNumber || n > maxTrackNumber {
		return "", false
	}
	return strconv.Itoa(n), true
}

func filenameMatches(pattern *regexp.Regexp, names []string) []map[string]string {
	groupNames := pattern.SubexpNames()
	trackGroup := pattern.SubexpIndex(groupTrack)
	matches := make([]map[string]string, 0, len(names))
	for _, name := range names {
		sub := pattern.FindStringSubmatch(name)
		if sub == nil {
			return nil
		}
		if trackGroup >= 0 {
			if _, ok := parseTrackNumber(sub[trackGroup]); !ok {
				return nil
			}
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

func patternMatchesValidFilename(pattern *regexp.Regexp, name string) bool {
	sub := pattern.FindStringSubmatch(name)
	if sub == nil {
		return false
	}
	if trackGroup := pattern.SubexpIndex(groupTrack); trackGroup >= 0 {
		_, ok := parseTrackNumber(sub[trackGroup])
		return ok
	}
	return true
}

// applyFilenameMatches applies parsed fields to any missing tags and reports
// whether the pattern yielded a title or artist. It returns ok=false when both
// the artist and title fields vary, meaning the pattern is ambiguous.
func applyFilenameMatches(tracks []Track, matches []map[string]string) (hasName, ok bool) {
	first := matches[0]
	_, hasTrack := first[groupTrack]
	artist, hasArtist := first[groupArtist]
	title, hasTitle := first[groupTitle]

	var artistValue, titleField string
	switch {
	case hasArtist && hasTitle:
		switch {
		case equalFilenameField(matches, groupArtist):
			artistValue = artist
			titleField = groupTitle
		case equalFilenameField(matches, groupTitle):
			artistValue = title
			titleField = groupArtist
		default:
			return false, false
		}
		hasName = true
	case hasArtist:
		artistValue = artist
		hasName = true
	case hasTitle:
		titleField = groupTitle
		hasName = true
	}

	for i := range tracks {
		track := &tracks[i]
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
			if n, ok := parseTrackNumber(matches[i][groupTrack]); ok {
				normtag.Set(track.Tags, normtag.TrackNumber, n)
			}
		}
	}
	return hasName, true
}

// releaseTagFields are the album-wide tags that may safely be copied from one
// track to its siblings. Track-level artist, title, track, and disc fields are
// intentionally excluded because they can vary per track (especially on
// compilations).
var releaseTagFields = []string{
	normtag.MusicBrainzReleaseID,
	normtag.MusicBrainzReleaseGroupID,
	normtag.MusicBrainzAlbumArtistID,
	normtag.MusicBrainzAlbumComment,
	normtag.Album,
	normtag.AlbumArtist,
	normtag.AlbumArtists,
	normtag.AlbumArtistCredit,
	normtag.AlbumArtistsCredit,
	normtag.Date,
	normtag.OriginalDate,
	normtag.MediaFormat,
	normtag.Label,
	normtag.CatalogueNum,
	normtag.Barcode,
	normtag.Compilation,
	normtag.ReleaseType,
}

// ReleaseTagFields returns the release-level tags that PropagateReleaseTags may
// fill from uniform sibling values.
func ReleaseTagFields() []string {
	return slices.Clone(releaseTagFields)
}

// PropagateReleaseTags fills missing release-level tag fields from sibling
// tracks when all tracks that already have the field agree on its value. It
// never copies track-level Artist/ArtistCredit fields, which can differ per
// track on compilations. For single-artist releases (a uniform, non-various
// AlbumArtist), missing track Artist tags are filled from AlbumArtist.
func PropagateReleaseTags(tracks []Track) {
	if len(tracks) == 0 {
		return
	}
	if len(tracks) >= 2 {
		for _, field := range releaseTagFields {
			value, ok := uniformFieldValue(tracks, field)
			if !ok {
				continue
			}
			for i := range tracks {
				if normtag.Get(tracks[i].Tags, field) != "" {
					continue
				}
				if tracks[i].Tags == nil {
					tracks[i].Tags = map[string][]string{}
				}
				normtag.Set(tracks[i].Tags, field, value...)
			}
		}
	}
	fillSingleArtistFromAlbumArtist(tracks)
}

func uniformFieldValue(tracks []Track, field string) ([]string, bool) {
	var value []string
	for i := range tracks {
		values := normtag.Values(tracks[i].Tags, field)
		if len(values) == 0 || values[0] == "" {
			continue
		}
		if value == nil {
			value = slices.Clone(values)
			continue
		}
		if !slices.Equal(value, values) {
			return nil, false
		}
	}
	return value, len(value) > 0
}

func fillSingleArtistFromAlbumArtist(tracks []Track) {
	albumArtists, ok := uniformFieldValue(tracks, normtag.AlbumArtist)
	if !ok || len(albumArtists) != 1 {
		return
	}
	albumArtist := albumArtists[0]
	if !isSingleArtist(albumArtist) {
		return
	}
	if slices.ContainsFunc(tracks, func(track Track) bool {
		return len(normtag.Values(track.Tags, normtag.AlbumArtists)) > 0
	}) {
		artists, ok := uniformFieldValue(tracks, normtag.AlbumArtists)
		if !ok || len(artists) > 1 {
			return
		}
	}
	for i := range tracks {
		if normtag.Get(tracks[i].Tags, normtag.Artist) != "" {
			continue
		}
		if tracks[i].Tags == nil {
			tracks[i].Tags = map[string][]string{}
		}
		normtag.Set(tracks[i].Tags, normtag.Artist, albumArtist)
	}
}

func equalFilenameField(matches []map[string]string, field string) bool {
	for _, m := range matches[1:] {
		if m[field] != matches[0][field] {
			return false
		}
	}
	return true
}
