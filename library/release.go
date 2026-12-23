// Package library provides release directory discovery and loading shared by
// wrtag commands and diagnostic checks.
package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.senan.xyz/wrtag/coverparse"
	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/originfile"
	"go.senan.xyz/wrtag/tags"
)

// Track is an audio file and its tags as read from the file.
type Track struct {
	Path string
	Tags map[string][]string
}

// Release is a release directory and the files and tracks it contains.
type Release struct {
	Dir string
	// Files are the regular files directly in Dir and one directory below,
	// matching wrtag's release directory semantics, sorted by path.
	Files []string
	// Tracks are readable audio files, sorted in playback order.
	Tracks []Track
	// Cover is the best cover art file found directly in Dir or one directory
	// below, if any.
	Cover string
	// OriginFile is the parsed gazelle-origin file directly in Dir, if any.
	OriginFile *originfile.OriginFile
	// Errors holds errors reading tracks. A release may still have usable tracks
	// alongside errors.
	Errors []error
}

// Scan reads a release directory without validating it as an importable
// release. Per-track tag read errors are collected in Release.Errors.
func Scan(dirPath string) (Release, error) {
	files, err := ListFiles(dirPath)
	if err != nil {
		return Release{}, fmt.Errorf("glob dir: %w", err)
	}

	var cover string
	var tracks []Track
	var trackErrs []error
	for _, path := range files {
		if coverparse.IsCover(path) {
			cover = coverparse.BestBetween(cover, path)
			continue
		}
		if !tags.CanRead(path) {
			continue
		}
		t, err := tags.ReadTags(path)
		if err != nil {
			trackErrs = append(trackErrs, fmt.Errorf("read track %q: %w", path, err))
			continue
		}
		tracks = append(tracks, Track{Path: path, Tags: t})
	}

	// parse https://github.com/x1ppy/gazelle-origin files, if one exists
	originFile, err := originfile.Find(dirPath)
	if err != nil {
		trackErrs = append(trackErrs, fmt.Errorf("find origin file: %w", err))
	}

	slices.SortFunc(tracks, func(a, b Track) int {
		return tags.CompareTracks(a.Path, a.Tags, b.Path, b.Tags)
	})

	return Release{
		Dir:        filepath.Clean(dirPath),
		Files:      files,
		Tracks:     tracks,
		Cover:      cover,
		OriginFile: originFile,
		Errors:     trackErrs,
	}, nil
}

// ListFiles returns the regular files directly in dir and one directory below,
// sorted by path. It follows symbolic links to regular files and child
// directories via os.Stat, matching filepath.Glob; Dirs does not traverse
// symlinked child directories. Missing directories and dangling links yield no
// files.
func ListFiles(dir string) ([]string, error) {
	mainPaths, err := fileutil.GlobDir(dir, "*")
	if err != nil {
		return nil, err
	}
	discPaths, err := fileutil.GlobDir(dir, "*/*")
	if err != nil {
		return nil, fmt.Errorf("glob dir for discs: %w", err)
	}

	var files []string
	for _, path := range slices.Concat(mainPaths, discPaths) {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("stat %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		files = append(files, filepath.Clean(path))
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}
