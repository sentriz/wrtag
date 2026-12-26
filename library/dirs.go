package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.senan.xyz/wrtag/originfile"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

var discDirNamePattern = regexp.MustCompile(`(?i)^(disc|cd|d)[ _-]?\d+$`)

// Dirs returns the sorted, deduplicated release directories under dirs, or
// under root when dirs is empty.
//
// Directories containing audio files directly are releases. Directories whose
// child directories are discs of the same release are returned as one
// multi-disc release: audio child directories all matching disc names (for
// example disc1/ and disc2/), or audio child directories sharing release tags
// with distinct disc numbers. An ordinary album directory is not merged into
// its parent just because sibling directories share release tags. A single
// audio subdirectory is only a release when an origin file says so. Empty
// directories are skipped.
//
// Symbolic links to regular files are followed, matching ListFiles. Symbolic
// links to child directories are not traversed, so symlinked disc directories
// are not discovered; a target that is itself a symlink is resolved first.
func Dirs(root string, dirs []string) ([]string, error) {
	var leaves []string
	err := WalkDirs(root, dirs, func(dir string) error {
		leaves = append(leaves, dir)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(leaves)
	return leaves, nil
}

// WalkDirs calls fn for each discovered release directory under dirs, or under
// root when dirs is empty, deduplicated across targets as discovery proceeds.
// Directories already yielded are skipped. If fn returns an error, discovery
// stops and WalkDirs returns that error.
func WalkDirs(root string, dirs []string, fn func(string) error) error {
	targets := dirs
	if len(targets) == 0 {
		if root == "" {
			return errors.New("no library root configured")
		}
		targets = []string{root}
	}

	var seen = map[string]struct{}{}
	for _, target := range targets {
		target = resolveTargetSymlink(target)
		target = promoteDiscTarget(target)
		if err := collectReleaseDirs(target, seen, fn); err != nil {
			return fmt.Errorf("walk %q: %w", target, err)
		}
	}
	return nil
}

func resolveTargetSymlink(path string) string {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return path
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// promoteDiscTarget returns the parent release directory when target is a disc
// directory of a multi-disc release, so linting or syncing an explicit disc
// path checks the whole release. Ordinary album directories are left alone
// even when a sibling shares release tags.
func promoteDiscTarget(target string) string {
	target = filepath.Clean(target)
	if !hasDirectAudio(target) {
		return target
	}
	parent := filepath.Dir(target)
	if parent == target {
		return target
	}
	children, err := audioChildDirs(parent)
	if err != nil {
		return target
	}
	if isMultiDisc(children) {
		return parent
	}
	return target
}

func audioChildDirs(dir string) ([]audioChild, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var children []audioChild
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		info, err := readDirectAudio(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if !info.hasAudio {
			continue
		}
		children = append(children, audioChild{
			name:       name,
			identity:   info.identity,
			discNumber: info.discNumber,
		})
	}
	return children, nil
}

type audioChild struct {
	name       string
	identity   string
	discNumber string
}

func collectReleaseDirs(dir string, seen map[string]struct{}, fn func(string) error) error {
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	var (
		hasAudioDirect bool
		hasDirectFile  bool
		childDirs      []string
	)
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			childDirs = append(childDirs, path)
			continue
		}
		info, err := statRegularFile(path)
		if err != nil {
			return err
		}
		if info == nil {
			// non-regular file or symlink to a directory
			continue
		}
		hasDirectFile = true
		if tags.CanRead(path) {
			hasAudioDirect = true
		}
	}

	if hasAudioDirect {
		return addLeaf(dir, seen, fn)
	}
	if len(childDirs) == 0 {
		if hasDirectFile {
			return addLeaf(dir, seen, fn)
		}
		return nil
	}

	var audioChildren []audioChild
	for _, child := range childDirs {
		info, err := readDirectAudio(child)
		if err != nil {
			return err
		}
		if !info.hasAudio {
			continue
		}
		audioChildren = append(audioChildren, audioChild{
			name:       filepath.Base(child),
			identity:   info.identity,
			discNumber: info.discNumber,
		})
	}
	numAudioChildren := len(audioChildren)
	if numAudioChildren == 0 {
		for _, child := range childDirs {
			if err := collectReleaseDirs(child, seen, fn); err != nil {
				return err
			}
		}
		return nil
	}

	origin, err := originfile.Find(dir)
	if err == nil && origin != nil {
		return addLeaf(dir, seen, fn)
	}

	// Multiple child directories that form one multi-disc release are a single
	// release, for example disc1/ and disc2/.
	if isMultiDisc(audioChildren) {
		return addLeaf(dir, seen, fn)
	}

	for _, child := range childDirs {
		// Child directories without audio alongside release audio children are
		// artwork/metadata folders, not separate releases.
		if !hasDirectAudio(child) && numAudioChildren > 0 && !hasSubdirs(child) {
			continue
		}
		if err := collectReleaseDirs(child, seen, fn); err != nil {
			return err
		}
	}
	return nil
}

// isMultiDisc reports whether audioChildren form one multi-disc release.
// Disc-named subdirectories are enough, including for untagged releases.
// Subdirectories with other names only qualify when they share release tags
// and carry distinct disc numbers; shared album tags alone are not enough
// because siblings may be duplicate copies of an ordinary album.
func isMultiDisc(children []audioChild) bool {
	if len(children) < 2 {
		return false
	}
	names := make([]string, len(children))
	for i, child := range children {
		names[i] = child.name
	}
	if allDiscDirNames(names) {
		return true
	}

	identities := map[string][]string{}
	for _, child := range children {
		if child.identity != "" {
			identities[child.identity] = append(identities[child.identity], child.discNumber)
		}
	}
	for _, discNumbers := range identities {
		if len(discNumbers) < 2 {
			continue
		}
		seenDiscs := map[int]struct{}{}
		for _, discNumber := range discNumbers {
			if n, ok := parseDiscNumber(discNumber); ok {
				seenDiscs[n] = struct{}{}
			}
		}
		if len(seenDiscs) >= 2 {
			return true
		}
	}
	return false
}

func parseDiscNumber(s string) (int, bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "/")
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}

func allDiscDirNames(names []string) bool {
	for _, name := range names {
		if !discDirNamePattern.MatchString(name) {
			return false
		}
	}
	return len(names) > 0
}

func hasDirectAudio(dir string) bool {
	_, hasAudio, err := firstDirectAudioFile(dir)
	return err == nil && hasAudio
}

func hasSubdirs(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return true
		}
	}
	return false
}

func addLeaf(dir string, seen map[string]struct{}, fn func(string) error) error {
	if _, ok := seen[dir]; ok {
		return nil
	}
	seen[dir] = struct{}{}
	return fn(dir)
}

// statRegularFile follows symlinks for path and returns its FileInfo when it is
// a regular file. Missing files, dangling symlinks, and non-regular entries
// such as symlinks to directories return nil, nil.
func statRegularFile(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	return info, nil
}

// firstDirectAudioFile returns the first readable audio file directly in dir,
// if any. Symbolic links to regular files are followed.
func firstDirectAudioFile(dir string) (string, bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := statRegularFile(path)
		if err != nil {
			return "", false, err
		}
		if info == nil || !tags.CanRead(path) {
			continue
		}
		return path, true, nil
	}
	return "", false, nil
}

type directAudioInfo struct {
	identity   string
	discNumber string
	hasAudio   bool
}

// readDirectAudio returns release metadata from only the first direct audio
// file in dir, if dir has any readable audio files. Reading one file avoids
// scanning every track in untagged directories. Tag read errors are ignored so
// discovery can continue; loading reports them later.
func readDirectAudio(dir string) (directAudioInfo, error) {
	path, hasAudio, err := firstDirectAudioFile(dir)
	if err != nil || !hasAudio {
		return directAudioInfo{hasAudio: hasAudio}, err
	}
	t, err := tags.ReadTags(path)
	if err != nil {
		return directAudioInfo{hasAudio: true}, nil
	}
	return directAudioInfo{
		identity:   trackReleaseIdentity(t),
		discNumber: normtag.Get(t, normtag.DiscNumber),
		hasAudio:   true,
	}, nil
}

func trackReleaseIdentity(t map[string][]string) string {
	if mbid := normtag.Get(t, normtag.MusicBrainzReleaseID); mbid != "" {
		return "mbid:" + mbid
	}
	album := normtag.Get(t, normtag.Album)
	artist := normtag.Get(t, normtag.AlbumArtist)
	if artist == "" {
		artist = normtag.Get(t, normtag.Artist)
	}
	if album != "" && artist != "" {
		return "album:" + album + "\x00" + artist
	}
	return ""
}
