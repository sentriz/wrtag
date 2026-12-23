package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"go.senan.xyz/wrtag/originfile"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

var discDirNamePattern = regexp.MustCompile(`(?i)^(disc|cd|d)[ _-]?\d+$`)

// Dirs returns the sorted, deduplicated release directories under dirs, or
// under root when dirs is empty.
//
// Directories containing audio files directly are releases. Directories whose
// child directories are discs of the same release (for example disc1/ and
// disc2/ sharing release tags, or matching disc names) are returned as one
// multi-disc release, matching wrtag.ReadReleaseDir. A single audio
// subdirectory is only a release when an origin file says so. Empty
// directories are skipped.
func Dirs(root string, dirs []string) ([]string, error) {
	targets := dirs
	if len(targets) == 0 {
		if root == "" {
			return nil, errors.New("no library root configured")
		}
		targets = []string{root}
	}

	var leaves []string
	var seen = map[string]struct{}{}
	for _, target := range targets {
		target = resolveTargetSymlink(target)
		target = promoteDiscTarget(target)
		if err := collectReleaseDirs(target, seen, &leaves); err != nil {
			return nil, fmt.Errorf("walk %q: %w", target, err)
		}
	}
	slices.Sort(leaves)
	return leaves, nil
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
// directory of a multi-disc release, so linting an explicit disc path checks
// the whole release.
func promoteDiscTarget(target string) string {
	target = filepath.Clean(target)
	identity, hasAudio, err := directAudioIdentity(target)
	if err != nil || !hasAudio || identity == "" {
		return target
	}
	parent := filepath.Dir(target)
	if parent == target {
		return target
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return target
	}
	var sameIdentity int
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		childIdentity, childHasAudio, err := directAudioIdentity(filepath.Join(parent, entry.Name()))
		if err != nil || !childHasAudio {
			continue
		}
		if childIdentity == identity {
			sameIdentity++
		}
	}
	if sameIdentity > 1 {
		return parent
	}
	return target
}

func collectReleaseDirs(dir string, seen map[string]struct{}, leaves *[]string) error {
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
		if entry.Type().IsRegular() {
			hasDirectFile = true
			if tags.CanRead(path) {
				hasAudioDirect = true
			}
		}
	}

	if hasAudioDirect {
		addLeaf(dir, seen, leaves)
		return nil
	}
	if len(childDirs) == 0 {
		if hasDirectFile {
			addLeaf(dir, seen, leaves)
		}
		return nil
	}

	var (
		numAudioChildren int
		audioChildNames  []string
		identities       = map[string]int{}
	)
	for _, child := range childDirs {
		identity, hasAudio, err := directAudioIdentity(child)
		if err != nil {
			return err
		}
		if !hasAudio {
			continue
		}
		numAudioChildren++
		audioChildNames = append(audioChildNames, filepath.Base(child))
		if identity != "" {
			identities[identity]++
		}
	}
	if numAudioChildren == 0 {
		for _, child := range childDirs {
			if err := collectReleaseDirs(child, seen, leaves); err != nil {
				return err
			}
		}
		return nil
	}

	origin, err := originfile.Find(dir)
	if err == nil && origin != nil {
		addLeaf(dir, seen, leaves)
		return nil
	}

	// Multiple child directories whose tracks share the same release tags are
	// one multi-disc release, for example disc1/ and disc2/.
	for _, count := range identities {
		if count > 1 {
			addLeaf(dir, seen, leaves)
			return nil
		}
	}
	// Fall back to disc directory names for untagged multi-disc releases.
	if numAudioChildren > 1 && allDiscDirNames(audioChildNames) {
		addLeaf(dir, seen, leaves)
		return nil
	}

	for _, child := range childDirs {
		// Child directories without audio alongside release audio children are
		// artwork/metadata folders, not separate releases.
		if !hasDirectAudio(child) && numAudioChildren > 0 && !hasSubdirs(child) {
			continue
		}
		if err := collectReleaseDirs(child, seen, leaves); err != nil {
			return err
		}
	}
	return nil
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
	_, hasAudio, err := directAudioIdentity(dir)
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

func addLeaf(dir string, seen map[string]struct{}, leaves *[]string) {
	if _, ok := seen[dir]; ok {
		return
	}
	seen[dir] = struct{}{}
	*leaves = append(*leaves, dir)
}

// directAudioIdentity returns the release identity of the first tagged audio
// file directly in dir, if dir has any readable audio files. Tag read errors
// are ignored so discovery can continue; loading reports them later.
func directAudioIdentity(dir string) (string, bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false, err
	}
	var hasAudio bool
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if !tags.CanRead(path) {
			continue
		}
		hasAudio = true
		t, err := tags.ReadTags(path)
		if err != nil {
			continue
		}
		if identity := trackReleaseIdentity(t); identity != "" {
			return identity, true, nil
		}
	}
	return "", hasAudio, nil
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
