// Package coverparse provides utilities for identifying and ranking cover art files.
// It implements heuristics to select the best cover image from multiple candidates
// based on filename patterns, art type keywords, and file format.
package coverparse

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// IsCover reports whether p is an image that may be used as the cover.
// Images such as spectrograms are never used, even when they are the only image.
func IsCover(p string) bool {
	if _, ok := filetypePriorities[strings.ToLower(filepath.Ext(p))]; !ok {
		return false
	}
	return slices.Max(posArtTypes(p)) <= 0
}

// Compare ranks two potential cover paths, suitable for [slices.SortFunc].
func Compare(a, b string) int {
	return cmp.Or(
		slices.Compare(posArtTypes(a), posArtTypes(b)),
		slices.Compare(posNumbers(a), posNumbers(b)),
		cmp.Compare(posFiletype(a), posFiletype(b)),
	)
}

// BestBetween updates the current best candidate if the new path is better.
func BestBetween(cover string, other string) string {
	if cover == "" {
		return other
	}
	if Compare(cover, other) > 0 {
		return other
	}
	return cover
}

var artTypePriorities = map[string]int{
	"front":       -3,
	"cover":       -3,
	"album":       -3,
	"folder":      -2,
	"albumart":    -2,
	"scan":        -1,
	"spectrogram": 1,
}

var artTypeExpr *regexp.Regexp

func init() {
	var quoted []string
	for k := range artTypePriorities {
		quoted = append(quoted, regexp.QuoteMeta(k))
	}
	slices.SortFunc(quoted, func(a, b string) int {
		return cmp.Or(
			len(b)-len(a),
			cmp.Compare(a, b),
		)
	})
	quoteExpr := strings.Join(quoted, "|")
	// keywords must start a word so that eg. "discovery" doesn't match "cover",
	// but may end mid-word so that eg. "frontcover" still matches "front"
	artTypeExpr = regexp.MustCompile(`(?:^|[^a-z])(` + quoteExpr + `)`)
}

func posArtTypes(path string) []int {
	path = strings.ToLower(path)
	matches := artTypeExpr.FindAllStringSubmatch(path, -1)
	if len(matches) == 0 {
		return []int{0}
	}
	r := make([]int, 0, len(matches))
	for _, m := range matches {
		if pos, ok := artTypePriorities[m[1]]; ok {
			r = append(r, pos)
		}
	}
	return r
}

var numbersExpr = regexp.MustCompile(`\d+`)

func posNumbers(path string) []int {
	matches := numbersExpr.FindAllString(path, -1)
	r := make([]int, 0, len(matches))
	for _, m := range matches {
		pos, err := strconv.Atoi(m)
		if errors.Is(err, strconv.ErrRange) {
			pos = math.MaxInt
		} else if err != nil {
			panic(fmt.Errorf("parse int from numbers expr: %w", err))
		}
		r = append(r, pos)
	}
	return r
}

var filetypePriorities = map[string]int{
	".png":  -2,
	".jpg":  -1,
	".jpeg": -1,
	".bmp":  -1,
	".gif":  -1,
}

func posFiletype(path string) int {
	path = strings.ToLower(path)
	pos := filetypePriorities[filepath.Ext(path)]
	return pos
}
