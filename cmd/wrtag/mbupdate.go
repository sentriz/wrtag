package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"go.senan.xyz/wrtag"
	"go.senan.xyz/wrtag/fileutil"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags/normtag"
)

func runMBUpdate(ctx context.Context, cfg *wrtag.Config, dirs []string, remove, dryRun bool) error {
	localIDs, err := collectLocalReleaseIDs(ctx, dirs)
	if err != nil {
		return fmt.Errorf("collect local releases: %w", err)
	}

	client := &cfg.MusicBrainzUserClient
	collectionID, err := client.ResolveReleaseCollection(ctx, cfg.MusicBrainzCollection)
	if err != nil {
		return fmt.Errorf("resolve collection: %w", err)
	}

	remoteIDs, err := client.CollectionReleases(ctx, collectionID)
	if err != nil {
		return fmt.Errorf("get collection releases: %w", err)
	}
	remoteSet := make(map[string]struct{}, len(remoteIDs))
	for _, id := range remoteIDs {
		remoteSet[id] = struct{}{}
	}

	localSet := make(map[string]struct{}, len(localIDs))
	for _, id := range localIDs {
		localSet[id] = struct{}{}
	}

	var toAdd []string
	for _, id := range localIDs {
		if _, ok := remoteSet[id]; !ok {
			toAdd = append(toAdd, id)
		}
	}

	var toRemove []string
	if remove {
		for _, id := range remoteIDs {
			if _, ok := localSet[id]; !ok {
				toRemove = append(toRemove, id)
			}
		}
		slices.Sort(toRemove)
	}

	if dryRun {
		for _, id := range toAdd {
			slog.InfoContext(ctx, "would add release to collection", "collection", collectionID, "release", id)
		}
		for _, id := range toRemove {
			slog.InfoContext(ctx, "would remove release from collection", "collection", collectionID, "release", id)
		}
		slog.InfoContext(ctx, "collection dry run complete", "collection", collectionID, "add", len(toAdd), "remove", len(toRemove))
		return nil
	}

	if len(toAdd) > 0 {
		if err := client.AddCollectionReleases(ctx, collectionID, toAdd); err != nil {
			return fmt.Errorf("add releases to collection: %w", err)
		}
	}
	if len(toRemove) > 0 {
		if err := client.RemoveCollectionReleases(ctx, collectionID, toRemove); err != nil {
			return fmt.Errorf("remove releases from collection: %w", err)
		}
	}

	slog.InfoContext(ctx, "collection updated", "collection", collectionID, "added", len(toAdd), "removed", len(toRemove))
	return nil
}

func collectLocalReleaseIDs(ctx context.Context, dirs []string) ([]string, error) {
	ids := map[string]struct{}{}
	for _, dir := range dirs {
		err := fileutil.WalkLeaves(dir, func(path string, _ fs.DirEntry) error {
			_, _, pathTags, err := wrtag.ReadReleaseDir(path)
			if err != nil {
				if errors.Is(err, wrtag.ErrNoTracks) {
					slog.DebugContext(ctx, "skipping dir without tracks", "path", path)
					return nil
				}
				return fmt.Errorf("read release dir %q: %w", path, err)
			}
			for _, pt := range pathTags {
				id := strings.ToLower(strings.TrimSpace(normtag.Get(pt.Tags, normtag.MusicBrainzReleaseID)))
				if id == "" {
					continue
				}
				if !musicbrainz.IsUUID(id) {
					slog.WarnContext(ctx, "skipping invalid release id", "path", pt.Path, "release", id)
					continue
				}
				ids[id] = struct{}{}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(ids)), nil
}
