// Package wrtag provides functionality for music file tagging and organisation.
// It allows for automatic lookup of music metadata from MusicBrainz, tagging files
// with proper metadata, and organising files in a directory structure based on
// a configurable path format.
package wrtag

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/KarpelesLab/reflink"
	"github.com/araddon/dateparse"
	"github.com/argusdusty/treelock"
	dmp "github.com/sergi/go-diff/diffmatchpatch"
	"go.senan.xyz/natcmp"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/coverparse"
	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/originfile"
	"go.senan.xyz/wrtag/partialdate"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

var (
	ErrScoreTooLow        = errors.New("score too low")
	ErrTrackCountMismatch = errors.New("track count mismatch")
	ErrNoTracks           = errors.New("no tracks in dir")
	ErrNotSortable        = errors.New("tracks in dir can't be sorted")
	ErrSelfCopy           = errors.New("can't copy self to self")
	ErrCopyOverlapsSource = errors.New("can't copy over source files in place")
	ErrDuplicateDestPath  = errors.New("tracks have the same destination path")
)

func IsNonFatalError(err error) bool {
	return errors.Is(err, ErrScoreTooLow) || errors.Is(err, ErrTrackCountMismatch)
}

const numTrackGenres = 6

const (
	thresholdSizeClean uint64 = 20 * 1e6   // 20 MB
	thresholdSizeTrim  uint64 = 3000 * 1e6 // 3000 MB
)

// SearchResult contains the results of a MusicBrainz lookup and potential import operation.
type SearchResult struct {
	Release    *musicbrainz.Release
	Query      musicbrainz.ReleaseQuery
	Score      float64
	DestDir    string
	Diff       []Diff
	OriginFile *originfile.OriginFile
}

// ImportCondition defines the conditions under which a release will be imported.
type ImportCondition uint8

const (
	HighScore ImportCondition = iota
	HighScoreOrMBID
	Always
)

// Config contains configuration options for processing music directories.
type Config struct {
	MusicBrainzClient     musicbrainz.MBClient
	CoverArtArchiveClient musicbrainz.CAAClient
	PathFormat            pathformat.Format
	DiffWeights           DiffWeights
	MinScore              float64
	TagConfig             TagConfig
	KeepFiles             map[string]struct{}
	Addons                []addon.Addon
	CoverSources          []musicbrainz.CoverSource
	CoverUpgrade          CoverUpgrade
	MaxCoverSize          int64
	FileMode              os.FileMode
}

// CoverUpgrade defines when cover art is fetched from the Cover Art Archive.
type CoverUpgrade string

const (
	CoverUpgradeMissing CoverUpgrade = "missing"
	CoverUpgradeAlways  CoverUpgrade = "always"
	CoverUpgradeNever   CoverUpgrade = "never"
)

// ProcessDir processes a music directory by looking up metadata on MusicBrainz and
// either moving, copying, or reflinking the files to a new location with proper tags.
// It returns a SearchResult containing information about the match and operation.
//
// The srcDir must be an absolute path.
// The cond parameter determines the conditions under which the import will proceed.
// The useMBID parameter can be used to force a specific MusicBrainz release ID.
func ProcessDir(
	ctx context.Context, cfg *Config,
	op FileSystemOperation, srcDir string, cond ImportCondition, useMBID string,
) (*SearchResult, error) {
	if cfg.PathFormat.Root() == "" {
		return nil, errors.New("no path format provided")
	}

	if !filepath.IsAbs(srcDir) {
		panic("src dir not abs") // this is a programmer error for now
	}

	if dir, err := filepath.EvalSymlinks(srcDir); err == nil {
		srcDir = dir
	}

	cover, originFile, pathTags, err := ReadReleaseDir(srcDir)
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	if len(pathTags) == 0 {
		return nil, ErrNoTracks
	}

	searchTags := pathTags[0].Tags

	var mbid = normtag.Get(searchTags, normtag.MusicBrainzReleaseID)
	if useMBID != "" {
		mbid = useMBID
	}

	query := musicbrainz.ReleaseQuery{
		MBReleaseID:      mbid,
		MBArtistID:       normtag.Get(searchTags, normtag.MusicBrainzArtistID),
		MBReleaseGroupID: normtag.Get(searchTags, normtag.MusicBrainzReleaseGroupID),
		Release:          normtag.Get(searchTags, normtag.Album),
		Artist:           cmp.Or(normtag.Get(searchTags, normtag.AlbumArtist), normtag.Get(searchTags, normtag.Artist)),
		Date:             parseAnyDate(normtag.Get(searchTags, normtag.Date)),
		Format:           normtag.Get(searchTags, normtag.MediaFormat),
		Label:            normtag.Get(searchTags, normtag.Label),
		CatalogueNum:     normtag.Get(searchTags, normtag.CatalogueNum),
		Barcode:          normtag.Get(searchTags, normtag.Barcode),
		NumTracks:        len(pathTags),
	}

	if mbid == "" {
		if err := extendQueryWithOriginFile(ctx, &query, originFile); err != nil {
			return nil, fmt.Errorf("use origin file: %w", err)
		}
	}

	release, err := cfg.MusicBrainzClient.SearchRelease(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search musicbrainz: %w", err)
	}

	releaseTracks := releaseTracks(release.Media)

	var score float64
	var diff []Diff
	{
		tagsOnly := mapFunc(pathTags, func(_ int, pt PathTags) map[string][]string { return pt.Tags })
		tracksOnly := mapFunc(releaseTracks, func(_ int, tm releaseTrack) musicbrainz.Track { return tm.track })

		score, diff = DiffRelease(cfg.DiffWeights, release, tracksOnly, tagsOnly)
	}

	if len(pathTags) != len(releaseTracks) {
		return &SearchResult{release, query, 0, "", diff, originFile}, fmt.Errorf("%w: %d remote / %d local", ErrTrackCountMismatch, len(releaseTracks), len(pathTags))
	}

	var shouldImport bool
	switch cond {
	case HighScoreOrMBID:
		shouldImport = score >= cfg.MinScore || mbid != ""
	case HighScore:
		shouldImport = score >= cfg.MinScore
	case Always:
		shouldImport = true
	}

	if !shouldImport {
		return &SearchResult{release, query, score, "", diff, originFile}, ErrScoreTooLow
	}

	destDir, err := DestDir(&cfg.PathFormat, release)
	if err != nil {
		return nil, fmt.Errorf("gen dest dir: %w", err)
	}

	origDestDir := destDir
	if dir, err := filepath.EvalSymlinks(destDir); err == nil {
		destDir = dir
	}

	labelInfo := musicbrainz.AnyLabelInfo(release)
	genres := musicbrainz.AnyGenres(release)

	// calculate new paths, rebasing to the resolved destDir if symlinks were involved
	destPaths := make([]string, 0, len(pathTags))
	for i, pt := range pathTags {
		trackMedia := releaseTracks[i]
		destPath, err := cfg.PathFormat.Execute(*release, trackMedia.media, trackMedia.track, strings.ToLower(filepath.Ext(pt.Path)))
		if err != nil {
			return nil, fmt.Errorf("create path: %w", err)
		}
		if origDestDir != destDir {
			destPath = filepath.Join(destDir, strings.TrimPrefix(destPath, origDestDir))
		}
		destPath = fileutil.TrimLength(destPath, 255)
		destPaths = append(destPaths, destPath)
	}

	// check the final dest paths for problems pathformat validation can't catch from sample data, like trimming or real
	// titles. prefer adding checks to pathformat validation where possible, so they fail at startup
	{
		var seen = map[string]struct{}{}
		for _, destPath := range destPaths {
			if _, ok := seen[destPath]; ok {
				return nil, fmt.Errorf("%w: %q", ErrDuplicateDestPath, destPath)
			}
			seen[destPath] = struct{}{}
		}
	}

	if err := guardInPlaceCopy(op, pathTags, destPaths); err != nil {
		return nil, err
	}

	var coverTmp string
	if cfg.CoverUpgrade != CoverUpgradeNever && (cover == "" || cfg.CoverUpgrade == CoverUpgradeAlways) {
		if !op.CanModifyDest() {
			slog.InfoContext(ctx, "fetch cover")
		} else {
			var err error
			coverTmp, err = maybeFetchUpgradedCover(ctx, &cfg.CoverArtArchiveClient, release, cfg.CoverSources, cover, cfg.MaxCoverSize)
			if err != nil {
				return nil, fmt.Errorf("fetch cover: %w", err)
			}
			if coverTmp != "" {
				defer os.Remove(coverTmp) //nolint:errcheck
			}
		}
	}

	// lock both source and destination directories
	unlock := lockPaths(
		srcDir,
		destDir,
	)
	released := false
	defer func() {
		if !released {
			unlock()
		}
	}()

	dc := NewDirContext()

	moveSources := make([]string, len(pathTags))
	for i := range pathTags {
		moveSources[i] = pathTags[i].Path
	}
	if isRealMove(op) {
		var cleanup func()
		moveSources, cleanup, err = stageCollidingMoves(ctx, op, dc, pathTags, destPaths, cfg.FileMode)
		if err != nil {
			return nil, fmt.Errorf("stage moves: %w", err)
		}
		defer cleanup()
	}

	// move/copy and tag
	for i := range pathTags {
		pt, rt, destPath := pathTags[i], releaseTracks[i], destPaths[i]

		if err := op.ProcessPath(ctx, dc, moveSources[i], destPath, cfg.FileMode); err != nil {
			return nil, fmt.Errorf("process path %q: %w", filepath.Base(pt.Path), err)
		}

		var destTags = map[string][]string{}
		WriteRelease(destTags, release, labelInfo, genres, &rt.media, &rt.track)
		ApplyTagConfig(destTags, pt.Tags, cfg.TagConfig)

		if lvl, slog := slog.LevelDebug, slog.Default(); slog.Enabled(ctx, lvl) {
			logTagChanges(ctx, pt.Path, lvl, pt.Tags, destTags)
		}

		if !op.CanModifyDest() {
			continue
		}
		if tags.Equal(pt.Tags, destTags) {
			// try to avoid more io if we can
			continue
		}

		if err := tags.WriteTags(destPath, destTags, tags.Clear); err != nil {
			return nil, fmt.Errorf("write tag file: %w", err)
		}
	}

	destCover, err := processCover(ctx, op, dc, destDir, cover, coverTmp, cfg.FileMode)
	if err != nil {
		return nil, fmt.Errorf("place cover: %w", err)
	}
	if !op.CanModifyDest() && destCover == "" {
		existingCovers, err := fileutil.GlobDir(destDir, "cover.*")
		if err != nil {
			return nil, fmt.Errorf("glob existing cover: %w", err)
		}
		for _, p := range existingCovers {
			dc.knownDestPaths[p] = struct{}{}
		}
	}

	// process addons with new files
	if op.CanModifyDest() {
		for _, addon := range cfg.Addons {
			if err := addon.ProcessRelease(ctx, destCover, destPaths); err != nil {
				return nil, fmt.Errorf("process addon: %w", err)
			}
		}
	}

	for kf := range cfg.KeepFiles {
		matches, err := fileutil.GlobDir(srcDir, kf)
		if err != nil {
			return nil, fmt.Errorf("glob keep file %q: %w", kf, err)
		}
		for _, src := range matches {
			// only keep regular files, so a pattern like "*" can't pick up disc dirs
			if info, err := os.Stat(src); err != nil || !info.Mode().IsRegular() {
				continue
			}
			// don't let a broad pattern overwrite the tracks or cover we've already placed
			if src == cover || slices.ContainsFunc(pathTags, func(pt PathTags) bool { return pt.Path == src }) {
				continue
			}
			name := filepath.Base(src)
			if err := op.ProcessPath(ctx, dc, src, filepath.Join(destDir, name), cfg.FileMode); err != nil {
				return nil, fmt.Errorf("process keep file %q: %w", name, err)
			}
		}
	}

	if err := trimDestDir(ctx, dc, destDir, op.CanModifyDest()); err != nil {
		return nil, fmt.Errorf("trim: %w", err)
	}

	unlock()
	released = true

	if srcDir != destDir {
		if err := op.PostSource(ctx, dc, cfg.PathFormat.Root(), srcDir); err != nil {
			return nil, fmt.Errorf("clean: %w", err)
		}
	}

	return &SearchResult{release, query, score, destDir, diff, originFile}, nil
}

type releaseTrack struct {
	track musicbrainz.Track
	media musicbrainz.Media
}

func releaseTracks(media []musicbrainz.Media) []releaseTrack {
	var numTracks int
	for _, media := range media {
		numTracks += len(media.Tracks)
		if media.Pregap != nil {
			numTracks++
		}
	}

	tracks := make([]releaseTrack, 0, numTracks)
	for _, media := range media {
		if strings.Contains(media.Format, "DVD") || strings.Contains(media.Format, "Blu-ray") {
			// not supported for now
			continue
		}
		if media.Pregap != nil {
			tracks = append(tracks, releaseTrack{
				track: *media.Pregap,
				media: media,
			})
		}
		for _, track := range media.Tracks {
			if track.Recording.Video {
				continue
			}
			if track.Title == "[data track]" {
				continue
			}
			tracks = append(tracks, releaseTrack{
				track: track,
				media: media,
			})
		}
	}
	return tracks
}

// PathTags associates a file path with its tags.
type PathTags struct {
	// Path is the file path
	Path string

	// Tags contains the audio file's metadata tags
	Tags map[string][]string
}

func isRealMove(op FileSystemOperation) bool {
	switch m := op.(type) {
	case Move:
		return !m.dryRun
	case *Move:
		return m != nil && !m.dryRun
	default:
		return false
	}
}

func isCopyLike(op FileSystemOperation) bool {
	switch m := op.(type) {
	case Copy:
		return true
	case *Copy:
		return m != nil
	case Reflink:
		return true
	case *Reflink:
		return m != nil
	default:
		return false
	}
}

func collisionPathKey(path string) string {
	return strings.ToLower(filepath.Clean(path))
}

// guardInPlaceCopy rejects Copy and Reflink operations when a destination path
// is also a source path. Unlike Move, these operations cannot safely stage
// sources to temporary paths without changing their source-preserving
// semantics, so overlapping in-place copies would overwrite unprocessed
// source files.
func guardInPlaceCopy(op FileSystemOperation, pathTags []PathTags, destPaths []string) error {
	if !isCopyLike(op) {
		return nil
	}
	destSet := make(map[string]struct{}, len(destPaths))
	for _, dest := range destPaths {
		destSet[collisionPathKey(dest)] = struct{}{}
	}
	for i, pt := range pathTags {
		src := filepath.Clean(pt.Path)
		if _, collision := destSet[collisionPathKey(src)]; !collision {
			continue
		}
		if src == filepath.Clean(destPaths[i]) {
			return fmt.Errorf("%w: %q", ErrSelfCopy, src)
		}
		return fmt.Errorf("%w: %q", ErrCopyOverlapsSource, src)
	}
	return nil
}

// stageCollidingMoves moves source files that are also destination paths of
// other tracks to unique temporary names before ProcessDir starts moving. A
// sequential in-place move (move on an existing library directory) can
// otherwise rename one track over another track that has not been moved yet,
// losing audio and tagging the wrong song. The returned cleanup restores any
// still-staged source files that are not again present at their original paths,
// and logs the ones that cannot be restored.
func stageCollidingMoves(
	ctx context.Context, op FileSystemOperation, dc DirContext,
	pathTags []PathTags, destPaths []string, mode os.FileMode,
) (sources []string, cleanup func(), err error) {
	sources = make([]string, len(pathTags))
	for i := range pathTags {
		sources[i] = pathTags[i].Path
	}
	destSet := make(map[string]struct{}, len(destPaths))
	for _, dest := range destPaths {
		destSet[collisionPathKey(dest)] = struct{}{}
	}

	var staged []struct{ src, tmp string }
	cleanup = func() {
		for i := len(staged) - 1; i >= 0; i-- {
			s := staged[i]
			if _, err := os.Lstat(s.tmp); err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					slog.WarnContext(ctx, "stat staged move", "path", s.tmp, "err", err)
				}
				continue
			}
			if _, err := os.Lstat(s.src); err == nil {
				slog.WarnContext(ctx, "stranded staged move file", "path", s.tmp, "original_path", s.src)
				continue
			} else if !errors.Is(err, os.ErrNotExist) {
				slog.WarnContext(ctx, "stat staged move original path", "path", s.src, "err", err)
				slog.WarnContext(ctx, "stranded staged move file", "path", s.tmp, "original_path", s.src)
				continue
			}
			if err := os.Rename(s.tmp, s.src); err != nil {
				slog.WarnContext(ctx, "restore staged move", "from", s.tmp, "to", s.src, "err", err)
			}
		}
	}

	for i, pt := range pathTags {
		src := filepath.Clean(pt.Path)
		dest := filepath.Clean(destPaths[i])
		if src == dest {
			continue
		}
		if _, collision := destSet[collisionPathKey(src)]; !collision {
			continue
		}

		tmp, err := uniqueMoveTempPath(filepath.Dir(src))
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		staged = append(staged, struct{ src, tmp string }{src, tmp})
		if err := op.ProcessPath(ctx, dc, src, tmp, mode); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("stage %q: %w", filepath.Base(src), err)
		}
		sources[i] = tmp
	}
	return sources, cleanup, nil
}

func uniqueMoveTempPath(dir string) (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("temp path random: %w", err)
	}
	for range 1000 {
		name := filepath.Join(dir, ".wrtag-move-"+hex.EncodeToString(buf[:]))
		if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
		if _, err := rand.Read(buf[:]); err != nil {
			return "", fmt.Errorf("temp path random: %w", err)
		}
	}
	return "", fmt.Errorf("couldn't find unique temp path in %q", dir)
}

// ReadReleaseDir reads a directory containing music files and extracts tags from each file.
// It returns the path to the cover image (if found), the parsed origin file (if found), and a slice of PathTags for
// each audio file. Files are sorted by disc number, directory, track number, and finally path.
func ReadReleaseDir(dirPath string) (string, *originfile.OriginFile, []PathTags, error) {
	mainPaths, err := fileutil.GlobDir(dirPath, "*")
	if err != nil {
		return "", nil, nil, fmt.Errorf("glob dir: %w", err)
	}
	discPaths, err := fileutil.GlobDir(dirPath, "*/*") // recurse once for any disc1/ disc2/ dirs
	if err != nil {
		return "", nil, nil, fmt.Errorf("glob dir for discs: %w", err)
	}

	var cover string
	var pathTags []PathTags

	paths := append(mainPaths, discPaths...)
	for _, path := range paths {
		if coverparse.IsCover(path) {
			cover = coverparse.BestBetween(cover, path)
			continue
		}

		if tags.CanRead(path) {
			tags, err := tags.ReadTags(path)
			if err != nil {
				return "", nil, nil, fmt.Errorf("read track: %w", err)
			}
			pathTags = append(pathTags, PathTags{
				Path: path,
				Tags: tags,
			})
			continue
		}
	}

	if len(pathTags) == 0 {
		return "", nil, nil, ErrNoTracks
	}

	// parse https://github.com/x1ppy/gazelle-origin files, if one exists
	originFile, err := originfile.Find(dirPath)
	if err != nil {
		return "", nil, nil, fmt.Errorf("find origin file: %w", err)
	}

	{
		// validate we aren't accidentally importing something like an artist folder, which may look
		// like a multi disc album to us, but will have all its tracks in one subdirectory. an origin
		// file means it's a release though, with only one of its disc dirs
		discDirs := map[string]struct{}{}
		for _, pt := range pathTags {
			discDirs[filepath.Dir(pt.Path)] = struct{}{}
		}
		if originFile == nil && len(discDirs) == 1 && filepath.Dir(pathTags[0].Path) != filepath.Clean(dirPath) {
			return "", nil, nil, fmt.Errorf("validate tree: %w", ErrNoTracks)
		}
	}

	if len(pathTags) >= 2 {
		// validate that we have track numbers, or track numbers in filenames to sort on. if we don't any
		// then releases that consist only of untitled tracks may get mixed up
		var haveNum, havePath = true, true
		for _, pt := range pathTags {
			if haveNum && normtag.Get(pt.Tags, normtag.TrackNumber) == "" {
				haveNum = false
			}
			if havePath && !strings.ContainsFunc(filepath.Base(pt.Path), func(r rune) bool { return '0' <= r && r <= '9' }) {
				havePath = false
			}
		}
		if !haveNum && !havePath {
			return "", nil, nil, fmt.Errorf("no track numbers or numbers in filenames present: %w", ErrNotSortable)
		}
	}

	slices.SortFunc(pathTags, func(a, b PathTags) int {
		return cmp.Or(
			natcmp.Compare(normtag.Get(a.Tags, normtag.DiscNumber), normtag.Get(b.Tags, normtag.DiscNumber)),   // disc numbers like "1", "2", "disc 1", "disc 10"
			natcmp.Compare(filepath.Dir(a.Path), filepath.Dir(b.Path)),                                         // might have disc folders instead of tags
			natcmp.Compare(normtag.Get(a.Tags, normtag.TrackNumber), normtag.Get(b.Tags, normtag.TrackNumber)), // track numbers, could be "A1" "B1" "1" "10" "100" "1/10" "2/10"
			natcmp.Compare(a.Path, b.Path), // fallback to paths
		)
	})

	return cover, originFile, pathTags, nil
}

// DestDir generates the destination directory path for a release based on the given path format.
func DestDir(pathFormat *pathformat.Format, release *musicbrainz.Release) (string, error) {
	if len(release.Media) == 0 || len(release.Media[0].Tracks) == 0 {
		return "", errors.New("empty release passed")
	}
	path, err := pathFormat.Execute(*release, release.Media[0], release.Media[0].Tracks[0], ".ext")
	if err != nil {
		return "", fmt.Errorf("create path: %w", err)
	}
	dir := filepath.Dir(path)
	return dir, nil
}

// WriteRelease populates a Tags structure with metadata from a MusicBrainz release and track.
// It writes both album-level tags (release title, artists, dates, labels) and track-level tags
// (track title, artists, track number) to the provided Tags instance.
func WriteRelease(
	t map[string][]string,
	release *musicbrainz.Release, labelInfo musicbrainz.LabelInfo, genres []musicbrainz.Genre,
	media *musicbrainz.Media, trk *musicbrainz.Track,
) {
	formatBool := func(b bool) string {
		if !b {
			return ""
		}
		return "1"
	}

	genreNames := make([]string, 0, numTrackGenres)
	for _, g := range genres[:min(6, len(genres))] {
		genreNames = append(genreNames, g.Name)
	}

	disambiguationParts := trimZero(release.ReleaseGroup.Disambiguation, release.Disambiguation)
	disambiguation := strings.Join(disambiguationParts, ", ")

	collectCredits := func(rels []musicbrainz.Relation, types ...string) (names, credits, ids []string) {
		for _, r := range rels {
			if r.Artist.ID != "" && slices.Contains(types, r.Type) && !slices.Contains(ids, r.Artist.ID) {
				names = append(names, r.Artist.Name)
				credits = append(credits, cmp.Or(r.TargetCredit, r.Artist.Name))
				ids = append(ids, r.Artist.ID)
			}
		}
		return
	}

	remixers, remixersCredit, remixerIDs := collectCredits(trk.Recording.Relations, "compiler", "mix-DJ", "remixer")
	producers, producersCredit, producerIDs := collectCredits(trk.Recording.Relations, "producer")
	conductors, conductorsCredit, conductorIDs := collectCredits(trk.Recording.Relations, "chorus master", "concertmaster", "conductor")
	engineers, engineersCredit, engineerIDs := collectCredits(trk.Recording.Relations, "audio", "balance", "editor", "engineer", "field recordist", "mastering", "mix", "programming", "recording", "sound")
	performers, performersCredit, performerIDs := collectCredits(trk.Recording.Relations, "chorus master", "concertmaster", "conductor", "instrument", "performer", "performing orchestra", "vocal")

	var workTitles, workIDs []string
	var workRelations []musicbrainz.Relation
	for _, r := range trk.Recording.Relations {
		if r.Work.ID == "" {
			continue
		}
		workTitles = append(workTitles, r.Work.Title)
		workIDs = append(workIDs, r.Work.ID)
		workRelations = append(workRelations, r.Work.Relations...)
	}

	composers, composersCredit, composerIDs := collectCredits(workRelations, "composer")
	lyricists, lyricistsCredit, lyricistIDs := collectCredits(workRelations, "lyricist")
	arrangers, arrangersCredit, arrangerIDs := collectCredits(slices.Concat(trk.Recording.Relations, workRelations), "arranger", "instrument arranger", "orchestrator", "vocal arranger")
	writers, writersCredit, writerIDs := collectCredits(workRelations, "composer", "librettist", "lyricist", "translator", "writer")

	// normtag.Set(t, x, trimZero(y)...) so that we clear out tags with no value from the map

	normtag.Set(t, normtag.Album, trimZero(release.Title)...)
	normtag.Set(t, normtag.AlbumArtist, trimZero(musicbrainz.ArtistsString(release.Artists))...)
	normtag.Set(t, normtag.AlbumArtists, trimZero(musicbrainz.ArtistsNames(release.Artists)...)...)
	normtag.Set(t, normtag.AlbumArtistCredit, trimZero(musicbrainz.ArtistsCreditString(release.Artists))...)
	normtag.Set(t, normtag.AlbumArtistsCredit, trimZero(musicbrainz.ArtistsCreditNames(release.Artists)...)...)
	normtag.Set(t, normtag.Date, trimZero(release.Date.String())...)
	normtag.Set(t, normtag.OriginalDate, trimZero(release.ReleaseGroup.FirstReleaseDate.String())...)
	normtag.Set(t, normtag.MediaFormat, trimZero(musicbrainz.AnyMedia(release).Format)...)
	normtag.Set(t, normtag.Label, trimZero(labelInfo.Label.Name)...)
	normtag.Set(t, normtag.CatalogueNum, trimZero(labelInfo.CatalogNumber)...)
	normtag.Set(t, normtag.Barcode, trimZero(release.Barcode)...)
	normtag.Set(t, normtag.Compilation, trimZero(formatBool(musicbrainz.IsCompilation(release.ReleaseGroup)))...)
	normtag.Set(t, normtag.ReleaseType, trimZero(releaseTypes(release.ReleaseGroup)...)...)

	normtag.Set(t, normtag.MusicBrainzReleaseID, trimZero(release.ID)...)
	normtag.Set(t, normtag.MusicBrainzReleaseGroupID, trimZero(release.ReleaseGroup.ID)...)
	normtag.Set(t, normtag.MusicBrainzAlbumArtistID, trimZero(mapFunc(release.Artists, func(_ int, v musicbrainz.ArtistCredit) string { return v.Artist.ID })...)...)
	normtag.Set(t, normtag.MusicBrainzAlbumComment, trimZero(disambiguation)...)

	normtag.Set(t, normtag.Title, trimZero(trk.Title)...)
	normtag.Set(t, normtag.Artist, trimZero(musicbrainz.ArtistsString(trk.Artists))...)
	normtag.Set(t, normtag.Artists, trimZero(musicbrainz.ArtistsNames(trk.Artists)...)...)
	normtag.Set(t, normtag.ArtistCredit, trimZero(musicbrainz.ArtistsCreditString(trk.Artists))...)
	normtag.Set(t, normtag.ArtistsCredit, trimZero(musicbrainz.ArtistsCreditNames(trk.Artists)...)...)
	normtag.Set(t, normtag.Genre, trimZero(cmp.Or(genreNames...))...)
	normtag.Set(t, normtag.Genres, trimZero(genreNames...)...)
	normtag.Set(t, normtag.TrackNumber, trimZero(strconv.Itoa(trk.Position))...)
	normtag.Set(t, normtag.TrackTotal, trimZero(strconv.Itoa(media.TrackCount))...)
	normtag.Set(t, normtag.DiscNumber, trimZero(strconv.Itoa(media.Position))...)
	normtag.Set(t, normtag.DiscTotal, trimZero(strconv.Itoa(len(release.Media)))...)
	normtag.Set(t, normtag.DiscSubtitle, trimZero(media.Title)...)

	normtag.Set(t, normtag.ISRC, trimZero(trk.Recording.ISRCs...)...)

	normtag.Set(t, normtag.Remixer, trimZero(strings.Join(remixers, ", "))...)
	normtag.Set(t, normtag.Remixers, trimZero(remixers...)...)
	normtag.Set(t, normtag.RemixerCredit, trimZero(strings.Join(remixersCredit, ", "))...)
	normtag.Set(t, normtag.RemixersCredit, trimZero(remixersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzRemixerID, trimZero(remixerIDs...)...)

	normtag.Set(t, normtag.Producer, trimZero(strings.Join(producers, ", "))...)
	normtag.Set(t, normtag.Producers, trimZero(producers...)...)
	normtag.Set(t, normtag.ProducerCredit, trimZero(strings.Join(producersCredit, ", "))...)
	normtag.Set(t, normtag.ProducersCredit, trimZero(producersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzProducerID, trimZero(producerIDs...)...)

	normtag.Set(t, normtag.Conductor, trimZero(strings.Join(conductors, ", "))...)
	normtag.Set(t, normtag.Conductors, trimZero(conductors...)...)
	normtag.Set(t, normtag.ConductorCredit, trimZero(strings.Join(conductorsCredit, ", "))...)
	normtag.Set(t, normtag.ConductorsCredit, trimZero(conductorsCredit...)...)
	normtag.Set(t, normtag.MusicBrainzConductorID, trimZero(conductorIDs...)...)

	normtag.Set(t, normtag.Composer, trimZero(strings.Join(composers, ", "))...)
	normtag.Set(t, normtag.Composers, trimZero(composers...)...)
	normtag.Set(t, normtag.ComposerCredit, trimZero(strings.Join(composersCredit, ", "))...)
	normtag.Set(t, normtag.ComposersCredit, trimZero(composersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzComposerID, trimZero(composerIDs...)...)

	normtag.Set(t, normtag.Lyricist, trimZero(strings.Join(lyricists, ", "))...)
	normtag.Set(t, normtag.Lyricists, trimZero(lyricists...)...)
	normtag.Set(t, normtag.LyricistCredit, trimZero(strings.Join(lyricistsCredit, ", "))...)
	normtag.Set(t, normtag.LyricistsCredit, trimZero(lyricistsCredit...)...)
	normtag.Set(t, normtag.MusicBrainzLyricistID, trimZero(lyricistIDs...)...)

	normtag.Set(t, normtag.Arranger, trimZero(strings.Join(arrangers, ", "))...)
	normtag.Set(t, normtag.Arrangers, trimZero(arrangers...)...)
	normtag.Set(t, normtag.ArrangerCredit, trimZero(strings.Join(arrangersCredit, ", "))...)
	normtag.Set(t, normtag.ArrangersCredit, trimZero(arrangersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzArrangerID, trimZero(arrangerIDs...)...)

	normtag.Set(t, normtag.Engineer, trimZero(strings.Join(engineers, ", "))...)
	normtag.Set(t, normtag.Engineers, trimZero(engineers...)...)
	normtag.Set(t, normtag.EngineerCredit, trimZero(strings.Join(engineersCredit, ", "))...)
	normtag.Set(t, normtag.EngineersCredit, trimZero(engineersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzEngineerID, trimZero(engineerIDs...)...)

	normtag.Set(t, normtag.Performer, trimZero(strings.Join(performers, ", "))...)
	normtag.Set(t, normtag.Performers, trimZero(performers...)...)
	normtag.Set(t, normtag.PerformerCredit, trimZero(strings.Join(performersCredit, ", "))...)
	normtag.Set(t, normtag.PerformersCredit, trimZero(performersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzPerformerID, trimZero(performerIDs...)...)

	normtag.Set(t, normtag.Writer, trimZero(strings.Join(writers, ", "))...)
	normtag.Set(t, normtag.Writers, trimZero(writers...)...)
	normtag.Set(t, normtag.WriterCredit, trimZero(strings.Join(writersCredit, ", "))...)
	normtag.Set(t, normtag.WritersCredit, trimZero(writersCredit...)...)
	normtag.Set(t, normtag.MusicBrainzWriterID, trimZero(writerIDs...)...)

	normtag.Set(t, normtag.Work, trimZero(workTitles...)...)
	normtag.Set(t, normtag.MusicBrainzWorkID, trimZero(workIDs...)...)

	normtag.Set(t, normtag.MusicBrainzRecordingID, trimZero(trk.Recording.ID)...)
	normtag.Set(t, normtag.MusicBrainzTrackID, trimZero(trk.ID)...)
	normtag.Set(t, normtag.MusicBrainzArtistID, trimZero(mapFunc(trk.Artists, func(_ int, v musicbrainz.ArtistCredit) string { return v.Artist.ID })...)...)
}

// Diff represents a comparison between two tag values, showing the differences
// using diff-match-patch format for visualization.
type Diff struct {
	Field         string
	Before, After []dmp.Diff
	Equal         bool
}

// DiffWeights maps tag field names to their relative importance when calculating match scores.
// Higher weights make differences in those fields have greater impact on the overall score.
type DiffWeights map[string]float64

// DiffRelease compares local tag files against a MusicBrainz release and calculates a match score.
// It returns a score (0-100) indicating match confidence and detailed diffs for each compared field.
// The weights parameter allows customizing the importance of different tag fields in the score calculation.
func DiffRelease(weights DiffWeights, release *musicbrainz.Release, tracks []musicbrainz.Track, tagFiles []map[string][]string) (float64, []Diff) {
	if len(tracks) == 0 {
		return 0, nil
	}

	labelInfo := musicbrainz.AnyLabelInfo(release)

	var score float64
	diff := Differ(&score)

	weight := func(t string) float64 {
		if w, ok := weights[t]; ok {
			return w
		}
		return 1
	}

	var diffs []Diff
	{
		tf := tagFiles[0]
		diffs = append(diffs,
			diff(weight("release"), "release", normtag.Get(tf, normtag.Album), release.Title),
			diff(weight("artist"), "artist", normtag.Get(tf, normtag.AlbumArtist), musicbrainz.ArtistsString(release.Artists)),
			diff(weight("label"), "label", normtag.Get(tf, normtag.Label), labelInfo.Label.Name),
			diff(weight("catalogue num"), "catalogue num", normtag.Get(tf, normtag.CatalogueNum), labelInfo.CatalogNumber),
			diff(weight("barcode"), "barcode", normtag.Get(tf, normtag.Barcode), release.Barcode),
			diff(weight("media format"), "media format", normtag.Get(tf, normtag.MediaFormat), musicbrainz.AnyMedia(release).Format),
		)
	}

	for i := range max(len(tagFiles), len(tracks)) {
		var a, b string
		if i < len(tagFiles) {
			tagFile := tagFiles[i]
			a = strings.Join(trimZero(normtag.Get(tagFile, normtag.Artist), normtag.Get(tagFile, normtag.Title)), " – ")
		}
		if i < len(tracks) {
			track := tracks[i]
			b = strings.Join(trimZero(musicbrainz.ArtistsString(track.Artists), track.Title), " – ")
		}
		diffs = append(diffs, diff(weight("track"), fmt.Sprintf("track %d", i+1), a, b))
	}

	return score, diffs
}

var (
	dm = dmp.New()
)

// Differ creates a difference function that compares two strings and updates a running score.
// The returned function calculates text differences and accumulates weighted distances for scoring.
func Differ(score *float64) func(weight float64, field string, a, b string) Diff {
	var total float64
	var totalDist float64

	return func(w float64, field, a, b string) Diff {
		diffs := dm.DiffMain(a, b, false)

		var d Diff
		d.Field = field
		d.Before = filterFunc(diffs, func(d dmp.Diff) bool { return d.Type <= dmp.DiffEqual })
		d.After = filterFunc(diffs, func(d dmp.Diff) bool { return d.Type >= dmp.DiffEqual })
		d.Equal = a == b

		if a == "" || b == "" {
			return d
		}

		// separate, norm diff for score calculation. only if we have both fields
		aNorm, bNorm := diffNormText(a), diffNormText(b)

		diffs = dm.DiffMain(aNorm, bNorm, false)
		totalDist += float64(dm.DiffLevenshtein(diffs)) * w
		total += float64(max(len([]rune(aNorm)), len([]rune(bNorm))))

		*score = 100 - (totalDist * 100 / total)

		return d
	}
}

func diffNormText(input string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		if unicode.IsNumber(r) {
			return r
		}
		return -1
	}, input)
}

// TagConfig defines which tags to preserve from source files and which to remove.
// This allows fine-tuning of the tagging process beyond the default behaviour.
type TagConfig struct {
	// Keep specifies additional tag fields to preserve from the source file
	Keep []string
	// Drop specifies tag fields to remove from the final output
	Drop []string
}

// ApplyTagConfig applies tag configuration rules to merge source tags into destination tags.
// It preserves specified tags from the source and removes unwanted tags according to the config.
func ApplyTagConfig(
	dest, source map[string][]string,
	conf TagConfig,
) {
	for _, k := range defaultKeepConfig {
		normtag.Set(dest, k, normtag.Values(source, k)...)
	}
	for _, k := range conf.Keep {
		normtag.Set(dest, k, normtag.Values(source, k)...)
	}
	for _, k := range conf.Drop {
		normtag.Set(dest, k)
	}
}

// defaultKeepConfig is set of tags which are kept as-is when replacing tags.
var defaultKeepConfig = []string{
	normtag.ReplayGainTrackGain,
	normtag.ReplayGainTrackPeak,
	normtag.ReplayGainAlbumGain,
	normtag.ReplayGainAlbumPeak,
	normtag.ReplayGainTrackRange,
	normtag.ReplayGainAlbumRange,
	normtag.ReplayGainReferenceLoudness,
	normtag.R128TrackGain,
	normtag.R128AlbumGain,
	normtag.BPM,
	normtag.Key,
	normtag.Lyrics,
	normtag.AcoustIDFingerprint,
	normtag.AcoustIDID,
	normtag.Encoder,
	normtag.EncodedBy,
	normtag.Comment,
}

// FileSystemOperation defines operations that can be performed on files during the import/tagging process.
// Implementations handle different ways to transfer files (move, copy, reflink) while maintaining consistent behaviours.
type FileSystemOperation interface {
	// CanModifyDest returns whether this operation can modify existing destination files.
	// Note: If down the line some sort of "in place" tagging operation is needed, then a `CanModifySource` may be appropriate too.
	CanModifyDest() bool

	// ProcessPath handles transferring a file from src to dest path.
	ProcessPath(ctx context.Context, dc DirContext, src, dest string, mode os.FileMode) error

	// PostSource performs any cleanup or post-processing on the source directory after all files have been processed.
	PostSource(ctx context.Context, dc DirContext, limit string, src string) error
}

// DirContext tracks known files in the destination directory. After a release is put in place,
// unknown files not in the DirContext will be deleted.
type DirContext struct {
	knownDestPaths map[string]struct{}
	movedSrcPaths  map[string]struct{}
}

func NewDirContext() DirContext {
	return DirContext{knownDestPaths: map[string]struct{}{}, movedSrcPaths: map[string]struct{}{}}
}

type Move struct {
	dryRun bool
}

func NewMove(dryRun bool) Move { return Move{dryRun: dryRun} }

func (m Move) CanModifyDest() bool {
	return !m.dryRun
}

func (m Move) ProcessPath(ctx context.Context, dc DirContext, src, dest string, mode os.FileMode) error {
	dc.knownDestPaths[dest] = struct{}{}

	if filepath.Clean(src) == filepath.Clean(dest) {
		return nil
	}

	dc.movedSrcPaths[src] = struct{}{}

	if m.dryRun {
		slog.InfoContext(ctx, "move", "from", src, "to", dest)
		return nil
	}

	if err := mkdirAllFileMode(filepath.Dir(dest), mode); err != nil {
		return fmt.Errorf("create dest path: %w", err)
	}

	if err := os.Rename(src, dest); err != nil {
		if errNo := syscall.Errno(0); errors.As(err, &errNo) && errNo == 18 /*  invalid cross-device link */ {
			// we tried to rename across filesystems. copy and delete instead
			if err := copyFile(src, dest); err != nil {
				return fmt.Errorf("copy from move: %w", err)
			}
			if err := os.Remove(src); err != nil {
				return fmt.Errorf("remove from move: %w", err)
			}
			if err := os.Chmod(dest, mode); err != nil {
				return fmt.Errorf("chmod dest: %w", err)
			}

			slog.DebugContext(ctx, "moved path", "from", src, "to", dest)
			return nil
		}

		return fmt.Errorf("rename: %w", err)
	}

	if err := os.Chmod(dest, mode); err != nil {
		return fmt.Errorf("chmod dest: %w", err)
	}

	slog.DebugContext(ctx, "moved path", "from", src, "to", dest)
	return nil
}

func (m Move) PostSource(ctx context.Context, dc DirContext, limit string, src string) error {
	if limit == "" {
		panic("empty limit dir")
	}

	toRemove := []string{src}
	toLock := src

	if fileutil.HasPrefix(src, limit) {
		for d := filepath.Dir(src); d != filepath.Clean(limit); d = filepath.Dir(d) {
			toRemove = append(toRemove, d)
			toLock = d // only highest parent
		}
	}

	unlock := lockPaths(toLock)
	defer unlock()

	for _, p := range toRemove {
		if err := safeRemoveAll(ctx, p, m.dryRun); err != nil {
			return fmt.Errorf("safe remove all: %w", err)
		}
	}

	return nil
}

type Copy struct {
	dryRun bool
}

func NewCopy(dryRun bool) Copy { return Copy{dryRun: dryRun} }

func (c Copy) CanModifyDest() bool {
	return !c.dryRun
}

func (c Copy) ProcessPath(ctx context.Context, dc DirContext, src, dest string, mode os.FileMode) error {
	dc.knownDestPaths[dest] = struct{}{}

	if filepath.Clean(src) == filepath.Clean(dest) {
		return ErrSelfCopy
	}

	if c.dryRun {
		slog.InfoContext(ctx, "copy", "from", src, "to", dest)
		return nil
	}

	if err := mkdirAllFileMode(filepath.Dir(dest), mode); err != nil {
		return fmt.Errorf("create dest path: %w", err)
	}

	if err := copyFile(src, dest); err != nil {
		return err
	}

	if err := os.Chmod(dest, mode); err != nil {
		return fmt.Errorf("chmod dest: %w", err)
	}

	slog.DebugContext(ctx, "copied path", "from", src, "to", dest)
	return nil
}

func (Copy) PostSource(ctx context.Context, dc DirContext, limit string, src string) error {
	return nil
}

type Reflink struct {
	dryRun bool
}

func NewReflink(dryRun bool) Reflink {
	return Reflink{dryRun: dryRun}
}

func (c Reflink) CanModifyDest() bool {
	return !c.dryRun
}

func (c Reflink) ProcessPath(ctx context.Context, dc DirContext, src, dest string, mode os.FileMode) error {
	dc.knownDestPaths[dest] = struct{}{}

	if filepath.Clean(src) == filepath.Clean(dest) {
		return ErrSelfCopy
	}

	if c.dryRun {
		slog.InfoContext(ctx, "reflink", "from", src, "to", dest)
		return nil
	}

	if err := mkdirAllFileMode(filepath.Dir(dest), mode); err != nil {
		return fmt.Errorf("create dest path: %w", err)
	}

	if err := reflink.Always(src, dest); err != nil {
		return fmt.Errorf("reflink file: %w", err)
	}

	if err := os.Chmod(dest, mode); err != nil {
		return fmt.Errorf("chmod dest: %w", err)
	}

	slog.DebugContext(ctx, "reflinked path", "from", src, "to", dest)
	return nil
}

func (Reflink) PostSource(ctx context.Context, dc DirContext, limit string, src string) error {
	return nil
}

// mkdirAllFileMode is like os.MkdirAll with a mode derived from the given file mode,
// adding an x bit wherever an r bit is set.
func mkdirAllFileMode(path string, fileMode os.FileMode) error {
	dirMode := fileMode.Perm()
	dirMode |= (dirMode & 0o444) >> 2
	return os.MkdirAll(path, dirMode)
}

// trimDestDir deletes all items in a destination dir that don't look like they should be there.
func trimDestDir(ctx context.Context, dc DirContext, dest string, canModifyDest bool) error {
	entries, err := os.ReadDir(dest)
	if !canModifyDest && errors.Is(err, os.ErrNotExist) {
		// this is fine if we're only doing a dry run
	} else if err != nil {
		return fmt.Errorf("read dir: %w", err)
	}

	var toDelete []string
	var size uint64
	for _, entry := range entries {
		path := filepath.Join(dest, entry.Name())
		if _, ok := dc.knownDestPaths[path]; ok {
			continue
		}
		if _, ok := dc.movedSrcPaths[path]; ok {
			continue
		}
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("get info: %w", err)
		}
		size += uint64(info.Size()) //nolint:gosec
		toDelete = append(toDelete, path)
	}
	if size > thresholdSizeTrim {
		return fmt.Errorf("extra files were too big to remove: %d/%d", size, thresholdSizeTrim)
	}

	var deleteErrs []error
	for _, p := range toDelete {
		if !canModifyDest {
			slog.InfoContext(ctx, "delete extra file", "path", p)
			continue
		}
		if err := os.Remove(p); err != nil {
			deleteErrs = append(deleteErrs, err)
		}
		slog.InfoContext(ctx, "deleted extra file", "path", p)
	}
	if err := errors.Join(deleteErrs...); err != nil {
		return fmt.Errorf("delete extra files: %w", err)
	}

	return nil
}

func copyFile(src, dest string) (err error) {
	srcf, err := os.Open(src) //nolint:gosec
	if err != nil {
		return fmt.Errorf("open src: %w", err)
	}
	defer srcf.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dest), "")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(tmp.Name()); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
	}()

	if _, err := io.Copy(tmp, srcf); err != nil {
		return fmt.Errorf("do copy: %w", err)
	}

	if st, err := srcf.Stat(); err == nil {
		if err := tmp.Chmod(st.Mode()); err != nil {
			return fmt.Errorf("chmod tmp: %w", err)
		}
	}

	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync tmp: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close tmp: %w", err)
	}

	if err := os.Rename(tmp.Name(), dest); err != nil {
		return fmt.Errorf("do rename: %w", err)
	}
	return nil
}

func maybeFetchUpgradedCover(ctx context.Context, caa *musicbrainz.CAAClient, release *musicbrainz.Release, sources []musicbrainz.CoverSource, cover string, maxSize int64) (string, error) {
	skipFunc := func(resp *http.Response) bool {
		if resp.ContentLength > maxSize {
			slog.WarnContext(ctx, "skipping downloading cover which is larger than max size", "size_bytes", resp.ContentLength, "max_size_bytes", maxSize)
			return true
		}
		if cover == "" {
			return false
		}
		info, err := os.Stat(cover)
		if err != nil {
			return false
		}
		return resp.ContentLength == info.Size()
	}

	coverTmp, err := downloadMusicBrainzCover(ctx, caa, release, sources, skipFunc)
	if err != nil {
		return "", fmt.Errorf("maybe fetch better cover: %w", err)
	}

	return coverTmp, nil
}

func processCover(
	ctx context.Context, op FileSystemOperation, dc DirContext,
	destDir, cover, coverNew string, mode os.FileMode,
) (string, error) {
	coverPath := func(p string) string {
		ext := strings.ToLower(filepath.Ext(p))
		return filepath.Join(destDir, "cover"+ext)
	}

	if coverNew != "" {
		destCover := coverPath(coverNew)
		if err := (Move{}).ProcessPath(ctx, dc, coverNew, destCover, mode); err != nil {
			return "", fmt.Errorf("move new cover to dest: %w", err)
		}
		return destCover, nil
	}

	if cover != "" {
		destCover := coverPath(cover)
		if err := op.ProcessPath(ctx, dc, cover, destCover, mode); err != nil {
			return "", fmt.Errorf("move file to dest: %w", err)
		}
		return destCover, nil
	}
	return "", nil
}

func downloadMusicBrainzCover(ctx context.Context, caa *musicbrainz.CAAClient, release *musicbrainz.Release, sources []musicbrainz.CoverSource, skipFunc func(*http.Response) bool) (string, error) {
	coverURL, err := caa.GetCoverURL(ctx, release, sources...)
	if err != nil {
		return "", err
	}
	if coverURL == "" {
		return "", nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coverURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := caa.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request cover url: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("caa returned non 2xx when downloading cover: %d", resp.StatusCode)
	}

	// try to avoid downloading
	if skipFunc(resp) {
		return "", nil
	}

	ext := strings.ToLower(path.Ext(coverURL))
	tmpf, err := os.CreateTemp("", ".wrtag-cover-tmp-*"+ext)
	if err != nil {
		return "", fmt.Errorf("mktmp: %w", err)
	}
	defer tmpf.Close()

	if _, err := io.Copy(tmpf, resp.Body); err != nil {
		return "", fmt.Errorf("copy to tmp: %w", err)
	}

	return tmpf.Name(), nil
}

func dirSize(path string) (uint64, error) {
	var size uint64
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("get info %w", err)
		}
		if !info.IsDir() {
			size += uint64(info.Size()) //nolint:gosec
		}
		return err
	})
	return size, err
}

func safeRemoveAll(ctx context.Context, src string, dryRun bool) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read dir: %w", err)
	}
	for _, entry := range entries {
		// skip if we have any child directories
		if entry.IsDir() {
			return nil
		}
	}

	if dryRun {
		slog.InfoContext(ctx, "remove all", "path", src)
		return nil
	}

	size, err := dirSize(src)
	if err != nil {
		return fmt.Errorf("get dir size for sanity check: %w", err)
	}
	if size > thresholdSizeClean {
		return fmt.Errorf("folder was too big for clean up: %d/%d", size, thresholdSizeClean)
	}

	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("error cleaning up folder: %w", err)
	}

	slog.DebugContext(ctx, "removed path", "path", src)
	return nil
}

func mapFunc[T, To any](elms []T, f func(int, T) To) []To {
	var res = make([]To, 0, len(elms))
	for i, v := range elms {
		res = append(res, f(i, v))
	}
	return res
}

func filterFunc[T any](elms []T, f func(T) bool) []T {
	var res = make([]T, 0, len(elms))
	for _, el := range elms {
		if f(el) {
			res = append(res, el)
		}
	}
	return res
}

func trimZero[T comparable](elms ...T) []T {
	var zero T
	return slices.DeleteFunc(elms, func(t T) bool { return t == zero })
}

func releaseTypes(rg musicbrainz.ReleaseGroup) []string {
	var types []string
	if rg.PrimaryType != "" {
		types = append(types, strings.ToLower(string(rg.PrimaryType)))
	}
	for _, st := range rg.SecondaryTypes {
		types = append(types, strings.ToLower(string(st)))
	}
	return types
}

func parseAnyDate(str string) partialdate.Date {
	layout, err := dateparse.ParseFormat(str)
	if err != nil {
		return partialdate.Date{}
	}
	d, _ := partialdate.Parse(layout, str)
	return d
}

func logTagChanges(ctx context.Context, fileKey string, lvl slog.Level, before, after map[string][]string) {
	fileKey = filepath.Base(fileKey)
	for k := range after {
		if before, after := before[k], after[k]; !slices.Equal(before, after) {
			slog.Log(ctx, lvl, "tag change", "file", fileKey, "key", k, "from", before, "to", after)
		}
	}
}

func extendQueryWithOriginFile(ctx context.Context, q *musicbrainz.ReleaseQuery, originFile *originfile.OriginFile) error { //nolint:unparam
	if originFile == nil {
		return nil
	}
	slog.DebugContext(ctx, "using origin file", "file", originFile)

	if originFile.RecordLabel != "" {
		q.Label = originFile.RecordLabel
	}
	if originFile.CatalogueNumber != "" {
		q.CatalogueNum = originFile.CatalogueNumber
	}
	if originFile.Media != "" {
		media := originFile.Media
		media = strings.ReplaceAll(media, "WEB", "Digital Media")
		q.Format = media
	}
	if originFile.EditionYear > 0 {
		q.Date = partialdate.Date{Time: time.Date(originFile.EditionYear, time.January, 1, 0, 0, 0, 0, time.UTC), Precision: partialdate.Year}
	}
	return nil
}

var trlock = treelock.NewTreeLock()

func lockPaths(paths ...string) func() {
	paths = lockPathRoots(paths)

	keys := make([][]string, 0, len(paths))
	for _, path := range paths {
		key := strings.Split(path, string(filepath.Separator))
		keys = append(keys, key)
	}

	trlock.LockMany(keys...)
	return func() {
		trlock.UnlockMany(keys...)
	}
}

// lockPathRoots reduces paths to non-overlapping ancestor roots. TreeLock
// deadlocks when asked to lock overlapping parent and child paths, and locking
// an ancestor already covers all of its descendants.
func lockPathRoots(paths []string) []string {
	cleaned := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.Clean(path)
		if !slices.Contains(cleaned, path) {
			cleaned = append(cleaned, path)
		}
	}
	slices.SortFunc(cleaned, func(a, b string) int {
		return cmp.Or(
			cmp.Compare(strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator))),
			cmp.Compare(a, b),
		)
	})

	roots := make([]string, 0, len(cleaned))
	for _, path := range cleaned {
		covered := false
		for _, root := range roots {
			if lockPathContains(root, path) {
				covered = true
				break
			}
		}
		if !covered {
			roots = append(roots, path)
		}
	}
	return roots
}

func lockPathContains(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
