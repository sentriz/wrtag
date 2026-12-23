package addon

import (
	"context"
	"fmt"

	"go.senan.xyz/wrtag/musicbrainz"
)

type Addon interface {
	Check() error
	ProcessRelease(ctx context.Context, cover string, paths []string) error
}

// Release is the in-memory view of a release as it moves through the match
// and tagging pipeline.
type Release struct {
	// Dir is the source directory of the release.
	Dir string
	// Tracks are the release's audio files.
	Tracks []Track
}

// Track describes one source file and its in-memory tags. Tags are only ever
// mutated in memory before matching; source files are not written to.
type Track struct {
	// SourcePath is the original path of the audio file.
	SourcePath string
	// DestPath is the destination path of the audio file. It is empty until a match succeeds.
	DestPath string
	// Tags are the in-memory tags used for matching and later applied to the destination file.
	Tags map[string][]string
}

// MatchEnricher is an optional interface implemented by addons that modify
// in-memory tags before the release is sorted, queried, and diffed.
type MatchEnricher interface {
	EnrichRelease(ctx context.Context, release *Release) error
}

// ContextProcessor is an optional interface implemented by addons that need
// the release context, including the source-to-destination path mapping, when
// processing a matched release.
type ContextProcessor interface {
	ProcessReleaseContext(ctx context.Context, release *Release, cover string) error
}

// Candidate is a MusicBrainz release candidate supplied by a CandidateProvider.
type Candidate struct {
	Release *musicbrainz.Release
	// TrackRecordingIDs lists the recording IDs matched to each local track,
	// aligned with the release's tracks, and is used to weight candidate scores.
	TrackRecordingIDs [][]string
}

// CandidateProvider is an optional interface implemented by addons that supply
// additional MusicBrainz release candidates before matching.
type CandidateProvider interface {
	CandidateReleases(ctx context.Context, release *Release, query musicbrainz.ReleaseQuery, mbClient *musicbrainz.MBClient) ([]Candidate, error)
}

// Config holds global service settings shared with addons.
type Config struct {
	AcoustIDAPIKey     string
	AcoustIDUserAPIKey string
}

// Configurable is an optional interface implemented by addons that use global
// service settings.
type Configurable interface {
	Configure(config Config)
}

var registry = map[string]func(conf string) (Addon, error){}

func Register[A Addon](name string, addn func(conf string) (A, error)) {
	if _, ok := registry[name]; ok {
		panic(fmt.Errorf("addon %q already registered", name))
	}
	registry[name] = func(conf string) (Addon, error) {
		return addn(conf)
	}
}

func New(name, conf string) (Addon, error) {
	newAddon, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("addon %q not found", name)
	}
	return newAddon(conf)
}
