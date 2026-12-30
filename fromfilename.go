package wrtag

import (
	"fmt"

	"go.senan.xyz/wrtag/fromfilename"
)

func pathTagsToTracks(pathTags []PathTags) []fromfilename.Track {
	tracks := make([]fromfilename.Track, len(pathTags))
	for i := range pathTags {
		if pathTags[i].Tags == nil {
			pathTags[i].Tags = map[string][]string{}
		}
		tracks[i] = fromfilename.Track{
			Path: pathTags[i].Path,
			Tags: pathTags[i].Tags,
		}
	}
	return tracks
}

// filenameEnrichConfig builds the filename pattern configuration, trying any
// user-supplied custom patterns before the built-in table.
func filenameEnrichConfig(customPatterns []string) (fromfilename.Config, error) {
	cfg := fromfilename.DefaultConfig()
	if len(customPatterns) == 0 {
		return cfg, nil
	}
	custom, err := fromfilename.CompilePatterns(customPatterns)
	if err != nil {
		return fromfilename.Config{}, fmt.Errorf("compile filename patterns: %w", err)
	}
	cfg.Patterns = append(custom, cfg.Patterns...)
	return cfg, nil
}

func enrichFromFilename(pathTags []PathTags, cfg fromfilename.Config) {
	fromfilename.EnrichFromFilename(pathTagsToTracks(pathTags), cfg)
}

func inferDiscNumbers(pathTags []PathTags) {
	fromfilename.InferDiscNumbers(pathTagsToTracks(pathTags))
}

func propagateReleaseTags(pathTags []PathTags) {
	fromfilename.PropagateReleaseTags(pathTagsToTracks(pathTags))
}

func enrichFromPath(srcDir, pathRoot string, pathTags []PathTags) {
	fromfilename.EnrichFromPath(srcDir, pathRoot, pathTagsToTracks(pathTags))
}

func filenameTrackNumbers(pathTags []PathTags, cfg fromfilename.Config) (map[string]string, bool) {
	return fromfilename.TrackNumbers(pathTagsToTracks(pathTags), cfg)
}

// enrichReleaseTags applies the configured opt-in enrichment passes in memory
// before querying and matching. FromFilename enables the full legacy behavior
// (filenames, sibling propagation, path inference, and filename ordering);
// FromPath and PropagateTags enable their passes independently.
func enrichReleaseTags(pathTags []PathTags, srcDir string, cfg *Config) error {
	if len(pathTags) == 0 {
		return nil
	}

	var filenameCfg fromfilename.Config
	if cfg.FromFilename {
		var err error
		filenameCfg, err = filenameEnrichConfig(cfg.FilenamePatterns)
		if err != nil {
			return err
		}
		enrichFromFilename(pathTags, filenameCfg)
		// Infer discs before filename track numbers and sorting so flat
		// multi-disc releases can order by disc and filename position.
		inferDiscNumbers(pathTags)
	}
	if cfg.FromFilename || cfg.PropagateTags {
		propagateReleaseTags(pathTags)
	}
	if cfg.FromFilename || cfg.FromPath {
		enrichFromPath(srcDir, cfg.PathFormat.Root(), pathTags)
	}
	if cfg.FromFilename {
		// ReadReleaseDir already validated that the release is sortable, so
		// enriching missing track numbers from filenames cannot make an
		// otherwise invalid directory valid. Re-sort because filename track
		// numbers may order tracks differently than paths alone.
		if filenameTracks, ok := filenameTrackNumbers(pathTags, filenameCfg); ok {
			sortReleaseDirWithFilenameTracks(pathTags, filenameTracks)
		} else {
			sortReleaseDir(pathTags)
		}
	}
	return nil
}
