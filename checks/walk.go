package checks

import (
	"context"
	"path/filepath"

	"go.senan.xyz/wrtag/library"
)

const NameRead = "read"

// WalkLibrary calls fn for each release directory under dirs, or root when
// dirs is empty. Release directories are visited in sorted order. Errors
// loading a subject are passed to fn in Subject.Errors so checks can continue.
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
			subject = Subject{Root: root, Dir: filepath.Clean(dir), Errors: []error{err}}
		}
		if err := fn(subject); err != nil {
			return err
		}
	}
	return nil
}

// LibraryDirs returns the sorted, deduplicated release directories under dirs,
// or under root when dirs is empty.
func LibraryDirs(root string, dirs []string) ([]string, error) {
	return library.Dirs(root, dirs)
}

// LoadSubject reads the release directory at dir into a Subject.
func LoadSubject(root, dir string) (Subject, error) {
	rel, err := library.Scan(dir)
	if err != nil {
		return Subject{}, err
	}
	return Subject{
		Root:   root,
		Dir:    rel.Dir,
		Files:  rel.Files,
		Tracks: rel.Tracks,
		Errors: rel.Errors,
	}, nil
}
