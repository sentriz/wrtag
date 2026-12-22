package mbcollection

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/tags"
	"go.senan.xyz/wrtag/tags/normtag"
)

func init() {
	addon.Register("mbcollection", NewMusicBrainzCollectionAddon)
}

// Addon adds imported releases to the configured MusicBrainz collection.
type Addon struct {
	mu       sync.Mutex
	pending  []string
	queued   map[string]struct{}
	services addon.Services
}

func NewMusicBrainzCollectionAddon(conf string) (*Addon, error) {
	if strings.TrimSpace(conf) != "" {
		return nil, fmt.Errorf("unknown option %q", conf)
	}
	return &Addon{queued: map[string]struct{}{}}, nil
}

func (a *Addon) Check() error {
	return nil
}

func (a *Addon) Configure(services addon.Services) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.services = services
}

func (a *Addon) ProcessRelease(ctx context.Context, cover string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	t, err := tags.ReadTags(paths[0])
	if err != nil {
		return fmt.Errorf("read tags: %w", err)
	}
	id := strings.ToLower(strings.TrimSpace(normtag.Get(t, normtag.MusicBrainzReleaseID)))
	if id == "" {
		return nil
	}
	if !musicbrainz.IsUUID(id) {
		return fmt.Errorf("invalid release ID %q: not a UUID", id)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.queued[id]; ok {
		return nil
	}
	a.queued[id] = struct{}{}
	a.pending = append(a.pending, id)
	return nil
}

func (a *Addon) Flush(ctx context.Context) error {
	a.mu.Lock()
	ids := a.pending
	a.pending = nil
	a.queued = map[string]struct{}{}
	services := a.services
	a.mu.Unlock()

	if len(ids) == 0 {
		return nil
	}
	if services.MusicBrainz == nil || services.MusicBrainzCollection == nil {
		return errors.New("mbcollection addon not configured")
	}
	client := services.MusicBrainz
	collectionID, err := client.ResolveReleaseCollection(ctx, *services.MusicBrainzCollection)
	if err != nil {
		return fmt.Errorf("resolve collection: %w", err)
	}
	if err := client.AddCollectionReleases(ctx, collectionID, ids); err != nil {
		return fmt.Errorf("add releases to collection: %w", err)
	}
	return nil
}

func (a *Addon) String() string {
	return "mbcollection"
}
