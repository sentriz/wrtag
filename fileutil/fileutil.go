// Package fileutil provides file system utilities for safe path handling,
// directory globbing, and walking directory trees.
package fileutil

import (
	"cmp"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/gosimple/unidecode"
	"golang.org/x/text/unicode/norm"
)

func GlobEscape(path string) string {
	var r strings.Builder
	for _, c := range path {
		switch c {
		case '*', '?', '[':
			r.WriteRune('[')
			r.WriteRune(c)
			r.WriteRune(']')
		default:
			r.WriteRune(c)
		}
	}
	return r.String()
}

func GlobDir(dir, pattern string) ([]string, error) {
	return filepath.Glob(filepath.Join(GlobEscape(dir), pattern))
}

var safePathReplacer = strings.NewReplacer(
	// unixy
	"\x00", "",
	string(filepath.Separator), " ",

	// windows
	`<`, "",
	`>`, "",
	`:`, "",
	`"`, "",
	`/`, "",
	`\`, "",
	`|`, "",
	`?`, "",
	`*`, "",
)

func SafePath(path string) string {
	path = safePathReplacer.Replace(path)
	path = normUnidecode(path)
	path = safePathReplacer.Replace(path) // some unidecode replaces can result in slashes
	path = strings.Join(strings.Fields(path), " ")
	path = cmp.Or(path, "_") // never return ""
	return path
}

// TrimLength truncates the final component of p to at most max bytes, preserving the file extension (if room).
func TrimLength(p string, mx int) string {
	base := filepath.Base(p)
	if len(base) <= mx {
		return p
	}
	ext := filepath.Ext(base)
	var truncated string
	if len(ext) >= mx {
		truncated = truncateBytesToRuneBoundary(base, mx)
	} else {
		truncated = strings.TrimRight(truncateBytesToRuneBoundary(base, mx-len(ext)), " ") + ext
	}
	return filepath.Join(filepath.Dir(p), truncated)
}

func truncateBytesToRuneBoundary(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func SafePathUnicode(path string) string {
	path = safePathReplacer.Replace(path)
	path = strings.Join(strings.Fields(path), " ")
	path = cmp.Or(path, "_")
	return path
}

// normUnidecode tries to be compatible with beets.io's version, though there are some slight differences.
// see https://github.com/beetbox/beets/blob/master/beets/library.py
//   - unicodedata.normalize('NFC', path) (from https://docs.python.org/3/library/unicodedata.html)
//   - unidecode(path)                    (from https://pypi.org/project/unicode/)
func normUnidecode(text string) string {
	text = norm.NFC.String(text)
	text = unidecode.Unidecode(text)
	return text
}

func WalkLeaves(root string, fn func(path string, d fs.DirEntry) error) error {
	var lastDepth int
	var lastPath string
	var lastDirEntry fs.DirEntry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		path = filepath.Clean(path)
		depth := strings.Count(path, string(filepath.Separator))
		var ferr error
		if depth <= lastDepth {
			ferr = fn(lastPath, lastDirEntry)
		}
		lastDepth, lastPath, lastDirEntry = depth, path, d
		return ferr
	})
	if err != nil {
		return err
	}
	if lastPath != "" {
		return fn(lastPath, lastDirEntry)
	}
	return nil
}

// ResolveSymlinks resolves symlinks in the longest existing prefix of path,
// leaving any non-existent suffix unchanged.
func ResolveSymlinks(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(ResolveSymlinks(dir), filepath.Base(path))
}

// HasPrefix checks a path has a prefix, making sure to respect path boundaries. So that /aa & /a does not match, but /a/a & /a does.
func HasPrefix(path, prefix string) bool {
	if prefix == "" {
		return true
	}
	if filepath.IsAbs(path) != filepath.IsAbs(prefix) {
		return false
	}

	prefix = filepath.Clean(prefix)
	path = filepath.Clean(path)

	return path == prefix || strings.HasPrefix(path, prefix+string(filepath.Separator))
}
