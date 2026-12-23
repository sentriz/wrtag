// Package pathformat provides template-based path formatting for organizing music files.
// It uses Go templates to generate file paths based on MusicBrainz release metadata,
// allowing flexible organization schemes.
package pathformat

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	texttemplate "text/template"

	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/musicbrainz"
)

var ErrInvalidFormat = errors.New("invalid format")
var ErrAmbiguousFormat = errors.New("ambiguous format")
var ErrBadRelease = errors.New("bad release")
var ErrBadData = errors.New("bad data")

const delimL, delimR = "{{", "}}"

type Format struct {
	tt   texttemplate.Template
	root string
}

func (pf *Format) Parse(str string) error {
	str = strings.TrimSpace(str)
	if str == "" {
		return fmt.Errorf("%w: empty format", ErrInvalidFormat)
	}
	if strings.Count(str, string(filepath.Separator)) < 2 {
		return fmt.Errorf("%w: not enough path segments", ErrInvalidFormat)
	}
	tmpl, err := texttemplate.
		New("template").
		Funcs(funcMap).
		Delims(delimL, delimR).
		Parse(str)
	if err != nil {
		return fmt.Errorf("%w: %w", err, ErrInvalidFormat)
	}
	if err := validate(Format{*tmpl, ""}); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	root, _, ok := strings.Cut(str, delimL)
	if !ok {
		return fmt.Errorf("find root: %w", ErrInvalidFormat)
	}
	root = filepath.Clean(root)
	*pf = Format{*tmpl, root}
	return nil
}

func (pf *Format) Root() string {
	return pf.root
}

func (pf *Format) Execute(release musicbrainz.Release, media musicbrainz.Media, track musicbrainz.Track, ext string) (string, error) {
	if len(pf.tt.Templates()) == 0 {
		return "", errors.New("not initialised yet")
	}

	data := Data{Release: release, Media: media, Track: track, Ext: ext}

	var buff strings.Builder
	if err := pf.tt.Execute(&buff, withLegacyFields(data)); err != nil {
		return "", fmt.Errorf("create path: %w", err)
	}
	destPath := buff.String()

	if strings.HasSuffix(destPath, string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q: output path has trailing slash", ErrBadData, destPath)
	}
	if strings.Contains(destPath, strings.Repeat(string(filepath.Separator), 2)) {
		return "", fmt.Errorf("%w: %q: output path would contain adjacent filepath seperators", ErrBadData, destPath)
	}
	destPath = filepath.Clean(destPath)
	return destPath, nil
}

type Data struct {
	Release musicbrainz.Release
	Media   musicbrainz.Media
	Track   musicbrainz.Track
	Ext     string
}

// ReleaseDir returns the destination directory for a release using its first
// track, matching wrtag's destination layout.
func (pf *Format) ReleaseDir(release *musicbrainz.Release) (string, error) {
	if len(release.Media) == 0 || len(release.Media[0].Tracks) == 0 {
		return "", errors.New("empty release passed")
	}
	path, err := pf.Execute(*release, release.Media[0], release.Media[0].Tracks[0], ".ext")
	if err != nil {
		return "", fmt.Errorf("create path: %w", err)
	}
	return filepath.Dir(path), nil
}

// DestDir returns the release destination directory and its symlink-resolved
// path when the directory already exists.
func (pf *Format) DestDir(release *musicbrainz.Release) (dir, resolvedDir string, err error) {
	dir, err = pf.ReleaseDir(release)
	if err != nil {
		return "", "", err
	}
	resolvedDir = dir
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		resolvedDir = resolved
	}
	return dir, resolvedDir, nil
}

// DestPath executes the format for a track, rebasing to the symlink-resolved
// release directory when it differs from the configured destination directory,
// and trims the final component to 255 bytes.
func (pf *Format) DestPath(
	release musicbrainz.Release, media musicbrainz.Media, track musicbrainz.Track,
	ext, origDestDir, destDir string,
) (string, error) {
	destPath, err := pf.Execute(release, media, track, ext)
	if err != nil {
		return "", err
	}
	if origDestDir != destDir {
		destPath = filepath.Join(destDir, strings.TrimPrefix(destPath, origDestDir))
	}
	return fileutil.TrimLength(destPath, 255), nil
}

func validate(f Format) error {
	var idc = 1
	newID := func() string {
		idc++
		return fmt.Sprintf("00000000-0000-0000-0000-%012d", idc)
	}

	newRelease := func(artist, name string, medias ...musicbrainz.Media) musicbrainz.Release {
		var release musicbrainz.Release
		release.ID = newID()
		release.Title = name
		release.ReleaseGroup.ID = newID()
		release.Artists = append(release.Artists, musicbrainz.ArtistCredit{Name: artist, Artist: musicbrainz.Artist{ID: newID(), Name: artist}})
		for i, m := range medias {
			m.Title = strconv.Itoa(i + 1)
			m.Position = i + 1
			release.Media = append(release.Media, m)
		}
		return release
	}

	newMedia := func(tracks ...string) musicbrainz.Media {
		var media musicbrainz.Media
		for i, t := range tracks {
			var track musicbrainz.Track
			track.ID = newID()
			track.Title = t
			track.Position = i + 1
			track.Number = strconv.Itoa(i + 1)
			track.Recording.ID = newID()
			track.Recording.Artists = append(track.Recording.Artists, musicbrainz.ArtistCredit{Name: t, Artist: musicbrainz.Artist{ID: newID(), Name: t}})
			media.Tracks = append(media.Tracks, track)
			media.TrackCount++
		}
		return media
	}

	compare := func(r1 musicbrainz.Release, m1 musicbrainz.Media, t1 musicbrainz.Track, r2 musicbrainz.Release, m2 musicbrainz.Media, t2 musicbrainz.Track) (bool, error) {
		path1, err := f.Execute(r1, m1, t1, "")
		if err != nil {
			return false, fmt.Errorf("execute data 1: %w", err)
		}
		path2, err := f.Execute(r2, m2, t2, "")
		if err != nil {
			return false, fmt.Errorf("execute data 2: %w", err)
		}
		return path1 == path2, nil
	}

	{
		r1 := newRelease("ar", "release-same", newMedia("track 1", "track 1"))
		r2 := newRelease("ar", "release-same", newMedia("track 2", "track 2"))
		eq, err := compare(
			r1, r1.Media[0], r1.Media[0].Tracks[0],
			r2, r2.Media[0], r2.Media[0].Tracks[1],
		)
		if err != nil {
			return err
		}
		if eq {
			return fmt.Errorf("%w: two different tracks have the same path", ErrAmbiguousFormat)
		}
	}

	{
		r1 := newRelease("ar", "release 1", newMedia("track same"))
		r2 := newRelease("ar", "release 2", newMedia("track same"))
		eq, err := compare(
			r1, r1.Media[0], r1.Media[0].Tracks[0],
			r2, r2.Media[0], r2.Media[0].Tracks[0],
		)
		if err != nil {
			return err
		}
		if eq {
			return fmt.Errorf("%w: two releases with the same track info results in the same path", ErrAmbiguousFormat)
		}
	}

	{
		r := newRelease("ar", "rel", newMedia("same title", "same title"))
		eq, err := compare(
			r, r.Media[0], r.Media[0].Tracks[0],
			r, r.Media[0], r.Media[0].Tracks[1],
		)
		if err != nil {
			return err
		}
		if eq {
			return fmt.Errorf("%w: tracks with identical titles result in the same path (missing track number?)", ErrAmbiguousFormat)
		}
	}

	{
		release := newRelease("ar", "release-name",
			newMedia("track", "track"),
			newMedia("track", "track"),
		)

		var dir string
		for _, media := range release.Media {
			for _, track := range media.Tracks {
				path, err := f.Execute(release, media, track, "")
				if err != nil {
					return fmt.Errorf("execute data: %w", err)
				}
				d := filepath.Dir(path)
				if dir != "" && d != dir {
					return fmt.Errorf("%w: multiple directories created for the same release", ErrAmbiguousFormat)
				}
				dir = d
			}
		}
	}

	{
		sep := string(filepath.Separator)
		cleanRelease := newRelease("ar", "rel", newMedia("track"))
		dirtyRelease := newRelease("a"+sep+"r", "r"+sep+"el", newMedia("tr"+sep+"ack"))
		cleanPath, err := f.Execute(cleanRelease, cleanRelease.Media[0], cleanRelease.Media[0].Tracks[0], "")
		if err != nil {
			return fmt.Errorf("execute clean data: %w", err)
		}
		dirtyPath, err := f.Execute(dirtyRelease, dirtyRelease.Media[0], dirtyRelease.Media[0].Tracks[0], "")
		if err != nil {
			return fmt.Errorf("execute dirty data: %w", err)
		}
		if strings.Count(cleanPath, sep) != strings.Count(dirtyPath, sep) {
			return fmt.Errorf("%w: path separator in data leaks into output path (missing safepath?)", ErrInvalidFormat)
		}
	}

	return nil
}

var funcMap = texttemplate.FuncMap{
	"join":                func(delim string, items []string) string { return strings.Join(items, delim) },
	"pad0":                func(amount, n int) string { return fmt.Sprintf("%0*d", amount, n) },
	"sort":                func(strs []string) []string { sort.Strings(strs); return strs },
	"safepath":            func(p string) string { return fileutil.SafePath(p) },
	"safepathUnicode":     func(p string) string { return fileutil.SafePathUnicode(p) },
	"artists":             musicbrainz.ArtistsNames,
	"artistsString":       musicbrainz.ArtistsString,
	"artistsEn":           musicbrainz.ArtistsEnNames,
	"artistsEnString":     musicbrainz.ArtistsEnString,
	"artistsCredit":       musicbrainz.ArtistsCreditNames,
	"artistsCreditString": musicbrainz.ArtistsCreditString,
	"artistsSort":         musicbrainz.ArtistsSortNames,
	"artistsSortString":   musicbrainz.ArtistsSortString,
	"releaseEn":           musicbrainz.ReleaseEnTitle,
	"releaseGroupEn":      musicbrainz.ReleaseGroupEnTitle,
	"releaseOrGroupEn":    musicbrainz.ReleaseOrGroupEnTitle,
	"disambiguation":      musicbrainz.ReleaseDisambiguation,
	"isCompilation":       musicbrainz.IsCompilation,

	"the": func(strs []string) []string {
		for i, s := range strs {
			if a, b, ok := strings.Cut(s, " "); ok && (strings.EqualFold(a, "the") || strings.EqualFold(a, "a")) {
				strs[i] = b + ", " + a
			}
		}
		return strs
	},
}

func withLegacyFields(d Data) any {
	return struct {
		Data
		ReleaseDisambiguation string
		IsCompilation         bool
	}{
		Data:                  d,
		ReleaseDisambiguation: musicbrainz.ReleaseDisambiguation(d.Release),
		IsCompilation:         musicbrainz.IsCompilation(d.Release.ReleaseGroup),
	}
}
