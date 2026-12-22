package checks

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/tags"
)

// WalkLibrary calls fn for each release leaf directory under dirs, or root
// when dirs is empty. Directories are visited in sorted order.
func WalkLibrary(ctx context.Context, root string, dirs []string, fn func(Subject) error) error {
	leaves, err := LibraryDirs(root, dirs)
	if err != nil {
		return err
	}
	for _, dir := range leaves {
		if err := ctx.Err(); err != nil {
			return err
		}
		subject, err := LoadSubject(root, dir)
		if err != nil {
			return fmt.Errorf("load subject %q: %w", dir, err)
		}
		if err := fn(subject); err != nil {
			return err
		}
	}
	return nil
}

// LibraryDirs returns the sorted, deduplicated release leaf directories under
// dirs, or under root when dirs is empty.
func LibraryDirs(root string, dirs []string) ([]string, error) {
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
		err := fileutil.WalkLeaves(target, func(path string, _ fs.DirEntry) error {
			path = filepath.Clean(path)
			if _, ok := seen[path]; ok {
				return nil
			}
			seen[path] = struct{}{}
			leaves = append(leaves, path)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %q: %w", target, err)
		}
	}
	slices.Sort(leaves)
	return leaves, nil
}

// LoadSubject reads the release directory at dir into a Subject.
func LoadSubject(root, dir string) (Subject, error) {
	files, err := ListFiles(dir)
	if err != nil {
		return Subject{}, err
	}

	tracks := make([]Track, 0, len(files))
	for _, path := range files {
		if !tags.CanRead(path) {
			continue
		}
		t, err := tags.ReadTags(path)
		if err != nil {
			return Subject{}, fmt.Errorf("read tags %q: %w", path, err)
		}
		tracks = append(tracks, Track{Path: path, Tags: t})
	}

	return Subject{
		Root:   root,
		Dir:    filepath.Clean(dir),
		Files:  files,
		Tracks: tracks,
	}, nil
}

// NewSubject builds a Subject for dir using tracks already read for the
// directory. The tracks are preserved in the given order.
func NewSubject(root, dir string, tracks []Track) (Subject, error) {
	files, err := ListFiles(dir)
	if err != nil {
		return Subject{}, err
	}
	return Subject{
		Root:   root,
		Dir:    filepath.Clean(dir),
		Files:  files,
		Tracks: tracks,
	}, nil
}

// ListFiles returns the regular files under dir, sorted by path.
func ListFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, filepath.Clean(path))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk dir: %w", err)
	}
	slices.Sort(files)
	return files, nil
}
