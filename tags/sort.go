package tags

import (
	"cmp"
	"path/filepath"

	"go.senan.xyz/natcmp"
	"go.senan.xyz/wrtag/tags/normtag"
)

// CompareTracks orders tracks by disc number, directory, track number, and
// finally path.
func CompareTracks(aPath string, aTags map[string][]string, bPath string, bTags map[string][]string) int {
	return cmp.Or(
		natcmp.Compare(normtag.Get(aTags, normtag.DiscNumber), normtag.Get(bTags, normtag.DiscNumber)),   // disc numbers like "1", "2", "disc 1", "disc 10"
		natcmp.Compare(filepath.Dir(aPath), filepath.Dir(bPath)),                                         // might have disc folders instead of tags
		natcmp.Compare(normtag.Get(aTags, normtag.TrackNumber), normtag.Get(bTags, normtag.TrackNumber)), // track numbers, could be "A1" "B1" "1" "10" "100" "1/10" "2/10"
		natcmp.Compare(aPath, bPath), // fallback to paths
	)
}
