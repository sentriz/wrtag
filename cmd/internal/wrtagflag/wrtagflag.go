// Package wrtagflag provides command-line flag parsing and configuration
// management utilities for wrtag commands.
package wrtagflag

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.senan.xyz/flagconf"
	"go.senan.xyz/wrtag"
	"go.senan.xyz/wrtag/addon"
	"go.senan.xyz/wrtag/checks"
	"go.senan.xyz/wrtag/clientutil"
	"go.senan.xyz/wrtag/musicbrainz"
	"go.senan.xyz/wrtag/notifications"
	"go.senan.xyz/wrtag/pathformat"
	"go.senan.xyz/wrtag/researchlink"
	"golang.org/x/time/rate"

	_ "go.senan.xyz/wrtag/addon/all"
)

func DefaultClient() {
	chain := clientutil.Chain(
		clientutil.WithRetry(5),
		clientutil.WithLogging(slog.Default()),
		clientutil.WithUserAgent(fmt.Sprintf(`%s/%s (https://github.com/sentriz/wrtag)`, wrtag.Name, wrtag.Version)),
	)

	http.DefaultTransport = chain(http.DefaultTransport)
}

func Parse() {
	userConfig, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}

	defaultConfigPath := filepath.Join(userConfig, wrtag.Name, "config")
	configPath := flag.String("config-path", defaultConfigPath, "Path to config file")

	printVersion := flag.Bool("version", false, "Print the version and exit")
	printConfig := flag.Bool("config", false, "Print the parsed config and exit")

	flag.Parse()
	flagconf.ReadEnvPrefix = func(_ *flag.FlagSet) string { return wrtag.Name }
	flagconf.ParseEnv()
	flagconf.ParseConfig(*configPath)

	if *printVersion {
		fmt.Printf("%s %s\n", flag.CommandLine.Name(), wrtag.Version)
		os.Exit(0)
	}
	if *printConfig {
		flag.VisitAll(func(f *flag.Flag) {
			fmt.Printf("%-16s %s\n", f.Name, f.Value)
		})
		os.Exit(0)
	}
}

func Config() *wrtag.Config {
	var cfg wrtag.Config

	flag.Var(&pathFormatParser{&cfg.PathFormat}, "path-format", "Path to root music directory including path format rules (see [Path format](#path-format))")

	flag.Var(&addonsParser{&cfg.Addons}, "addon", "Define an addon for extra metadata writing (see [Addons](#addons)) (stackable)")

	cfg.KeepFiles = map[string]struct{}{}
	flag.Var(&keepFileParser{cfg.KeepFiles}, "keep-file", "Define an extra file path or glob pattern to keep when moving/copying to root dir (stackable)")

	cfg.ImportChecks = []checks.ImportCheck{}
	flag.Var(&importCheckParser{&cfg.ImportChecks}, "import-check", "Run a check before importing with a policy: warn (default), skip-release, or abort (stackable)")

	cfg.DiffWeights = wrtag.DiffWeights{}
	flag.Var(&diffWeightsParser{cfg.DiffWeights}, "diff-weight", "Adjust distance weighting for a tag (0 to ignore) (stackable)")

	flag.Float64Var(&cfg.MinScore, "score-min", 95, "The minimum score percentage (0-100) required for a MusicBrainz match to be considered valid")

	cfg.TagConfig = wrtag.TagConfig{}
	flag.Var(&tagConfigParser{&cfg.TagConfig}, "tag-config", "Specify tag keep and drop rules when writing new tag revisions (see [Tagging](#tagging)) (stackable)")

	cfg.LintIgnoreTags = []string{}
	flag.Var(&lintIgnoreTagParser{&cfg.LintIgnoreTags}, "lint-ignore-tag", "Ignore a tag name when checking for unrecognised tags with wrtag lint (stackable)")

	flag.StringVar(&cfg.MusicBrainzClient.BaseURL, "mb-base-url", `https://musicbrainz.org/ws/2/`, "MusicBrainz base URL")

	cfg.MusicBrainzClient.Limiter = rate.NewLimiter(rate.Every(1*time.Second), 1)
	flag.Var(&rateLimitParser{cfg.MusicBrainzClient.Limiter}, "mb-rate-limit", "MusicBrainz rate limit duration")

	cfg.MusicBrainzClient.HTTPClient = &http.Client{Timeout: 60 * time.Second}

	flag.StringVar(&cfg.CoverArtArchiveClient.BaseURL, "caa-base-url", `https://coverartarchive.org/`, "CoverArtArchive base URL")

	cfg.CoverArtArchiveClient.Limiter = rate.NewLimiter(rate.Inf, 0)
	flag.Var(&rateLimitParser{cfg.CoverArtArchiveClient.Limiter}, "caa-rate-limit", "CoverArtArchive rate limit duration")

	cfg.CoverArtArchiveClient.HTTPClient = &http.Client{Timeout: 30 * time.Second}

	cfg.CoverSources = []musicbrainz.CoverSource{musicbrainz.CoverSourceRelease, musicbrainz.CoverSourceReleaseGroup}
	flag.Var(&coverSourceParser{sources: &cfg.CoverSources}, "cover-source", "Fetch cover art from the given source, \"release\" or \"release-group\", in order (stackable)")

	cfg.CoverUpgrade = wrtag.CoverUpgradeMissing
	flag.Var(&coverUpgradeParser{&cfg.CoverUpgrade}, "cover-upgrade", "Fetch cover art when \"missing\" locally, \"always\" to upgrade local covers, or \"never\"")

	cfg.MaxCoverSize = 8 * 1024 * 1024
	flag.Var(&sizeParser{&cfg.MaxCoverSize}, "cover-max-size", "Maximum size in B, KiB, MiB, or GiB for fetched cover art")

	cfg.FileMode = defaultFileMode
	flag.Var(&fileModeParser{&cfg.FileMode}, "file-mode", "File mode for destinations files (on Unix-like systems, the default respects current umask)")

	return &cfg
}

func Notifications() *notifications.Notifications {
	var n notifications.Notifications
	flag.Var(&notificationsParser{&n}, "notification-uri", "Add a shoutrrr notification URI for an event (see [Notifications](#notifications)) (stackable)")
	return &n
}

func ResearchLinks() *researchlink.Builder {
	var r researchlink.Builder
	flag.Var(&researchLinkParser{&r}, "research-link", "Define a helper URL to help find information about an unmatched release (stackable)")
	return &r
}

func ResearchQuery(r *wrtag.SearchResult, imported bool) researchlink.Query {
	var q researchlink.Query
	q.Artist = r.Query.Artist
	q.Album = r.Query.Release
	q.Barcode = r.Query.Barcode
	q.Date = r.Query.Date

	if r.Release != nil && imported {
		q.MBID = r.Release.ID
	}

	return q
}

var _ flag.Value = (*pathFormatParser)(nil)
var _ flag.Value = (*researchLinkParser)(nil)
var _ flag.Value = (*notificationsParser)(nil)
var _ flag.Value = (*diffWeightsParser)(nil)
var _ flag.Value = (*keepFileParser)(nil)
var _ flag.Value = (*lintIgnoreTagParser)(nil)
var _ flag.Value = (*importCheckParser)(nil)
var _ flag.Value = (*addonsParser)(nil)

type pathFormatParser struct{ *pathformat.Format }

func (pf *pathFormatParser) Set(value string) error {
	value, err := filepath.Abs(value)
	if err != nil {
		return fmt.Errorf("make abs: %w", err)
	}
	if err := pf.Parse(value); err != nil {
		return v30MigrationHint(err)
	}
	return nil
}
func (pf pathFormatParser) String() string {
	if pf.Format == nil || pf.Root() == "" {
		return ""
	}
	return pf.Root() + "/..."
}

// TODO: delete after June 2026.
//
//nolint:godox
func v30MigrationHint(err error) error {
	return fmt.Errorf("%w (NOTE: wrtag v0.30.0 changed the data available to path-format. if your config is from v0.2x, you need to migrate. please see https://github.com/sentriz/wrtag/releases/tag/v0.30.0)", err)
}

type researchLinkParser struct{ *researchlink.Builder }

func (r *researchLinkParser) Set(value string) error {
	name, value, _ := strings.Cut(value, " ")
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	err := r.AddSource(name, value)
	return err
}
func (r researchLinkParser) String() string {
	if r.Builder == nil {
		return ""
	}
	var names []string
	for s := range r.Builder.Sources() {
		names = append(names, s)
	}
	return strings.Join(names, ", ")
}

type notificationsParser struct{ *notifications.Notifications }

func (n *notificationsParser) Set(value string) error {
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return errors.New("invalid notification uri format. expected eg \"ev1,ev2 uri [suppress-after-action 30s]\"")
	}
	eventsRaw, uri := parts[0], parts[1]

	var suppressAfterAction time.Duration
	if len(parts) >= 4 && parts[2] == "suppress-after-action" {
		var err error
		suppressAfterAction, err = time.ParseDuration(parts[3])
		if err != nil {
			return fmt.Errorf("parse suppress duration: %w", err)
		}
	}

	var lineErrs []error
	for ev := range strings.SplitSeq(eventsRaw, ",") {
		ev = strings.TrimSpace(ev)
		if err := n.AddDestination(ev, uri, suppressAfterAction); err != nil {
			lineErrs = append(lineErrs, err)
			continue
		}
	}
	return errors.Join(lineErrs...)
}
func (n notificationsParser) String() string {
	if n.Notifications == nil {
		return ""
	}
	var parts []string
	for ev, dest := range n.Notifications.Destinations() {
		uri, _ := url.Parse(dest.URI)
		part := fmt.Sprintf("%s: %s://%s/...", ev, uri.Scheme, uri.Host)
		if dest.SuppressAfterAction > 0 {
			part += fmt.Sprintf(" (suppress after action %s)", dest.SuppressAfterAction)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

type diffWeightsParser struct{ wrtag.DiffWeights }

func (tw diffWeightsParser) Set(value string) error {
	const sep = " "
	i := strings.LastIndex(value, sep)
	if i < 0 {
		return errors.New("invalid diff weight format. expected eg \"tag name 0.5\"")
	}
	k := strings.TrimSpace(value[:i])
	weightStr := strings.TrimSpace(value[i+len(sep):])
	weight, err := strconv.ParseFloat(weightStr, 64)
	if err != nil {
		return fmt.Errorf("parse weight: %w", err)
	}
	tw.DiffWeights[k] = weight
	return nil
}
func (tw diffWeightsParser) String() string {
	var parts []string
	for a, b := range tw.DiffWeights {
		parts = append(parts, fmt.Sprintf("%s: %.2f", a, b))
	}
	return strings.Join(parts, ", ")
}

type tagConfigParser struct{ *wrtag.TagConfig }

func (tw tagConfigParser) Set(value string) error {
	op, tag, ok := strings.Cut(value, " ")
	if !ok {
		return errors.New("invalid tag config format. expected eg \"<op> <tag>\"")
	}
	switch op {
	case "keep":
		tw.Keep = append(tw.Keep, tag)
	case "drop":
		tw.Drop = append(tw.Drop, tag)
	default:
		return fmt.Errorf("invalid tag config op %q", op)
	}
	return nil
}

func (tw tagConfigParser) String() string {
	if tw.TagConfig == nil {
		return ""
	}
	var parts []string
	for _, k := range tw.Keep {
		parts = append(parts, fmt.Sprintf("keep %q", k))
	}
	for _, k := range tw.Drop {
		parts = append(parts, fmt.Sprintf("drop %q", k))
	}
	return strings.Join(parts, ", ")
}

type lintIgnoreTagParser struct{ tags *[]string }

func (p *lintIgnoreTagParser) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("tag must not be empty")
	}
	*p.tags = append(*p.tags, value)
	return nil
}
func (p lintIgnoreTagParser) String() string {
	if p.tags == nil {
		return ""
	}
	return strings.Join(*p.tags, ", ")
}

type keepFileParser struct{ m map[string]struct{} }

func (kf keepFileParser) Set(value string) error {
	// keep files must be directly in the release dir. nested dirs in an album would break sync,
	// which treats leaf dirs as albums
	if slices.ContainsFunc([]byte(value), os.IsPathSeparator) {
		return fmt.Errorf("invalid keep file %q: must not contain a path separator", value)
	}
	if _, err := filepath.Match(value, ""); err != nil {
		return fmt.Errorf("invalid keep file pattern %q: %w", value, err)
	}
	kf.m[value] = struct{}{}
	return nil
}
func (kf *keepFileParser) String() string {
	var parts []string
	for k := range kf.m {
		parts = append(parts, k)
	}
	return strings.Join(parts, ", ")
}

type importCheckParser struct {
	checks *[]checks.ImportCheck
}

func (p *importCheckParser) Set(value string) error {
	spec, err := checks.ParseImportSpec(value)
	if err != nil {
		return err
	}
	check, err := checks.New(spec.Name, spec.Options)
	if err != nil {
		return fmt.Errorf("import check %q: %w", spec.Name, err)
	}
	*p.checks = append(*p.checks, checks.ImportCheck{Check: check, Policy: spec.Policy})
	return nil
}
func (p importCheckParser) String() string {
	if p.checks == nil {
		return ""
	}
	var parts []string
	for _, c := range *p.checks {
		parts = append(parts, fmt.Sprintf("%s %s", c.Check.Name(), c.Policy))
	}
	return strings.Join(parts, ", ")
}

type addonsParser struct {
	addons *[]addon.Addon
}

func (a *addonsParser) Set(value string) error {
	name, rest, _ := strings.Cut(strings.TrimLeft(value, " "), " ")
	addn, err := addon.New(name, rest)
	if err != nil {
		return fmt.Errorf("addon %q: %w", name, err)
	}
	if err := addn.Check(); err != nil {
		return fmt.Errorf("addon %q check failed: %w", name, err)
	}
	*a.addons = append(*a.addons, addn)
	return nil
}
func (a addonsParser) String() string {
	if a.addons == nil {
		return ""
	}
	var parts []string
	for _, a := range *a.addons {
		parts = append(parts, fmt.Sprint(a))
	}
	return strings.Join(parts, ", ")
}

type coverSourceParser struct {
	sources *[]musicbrainz.CoverSource
	set     bool
}

func (cs *coverSourceParser) Set(value string) error {
	source := musicbrainz.CoverSource(value)
	switch source {
	case musicbrainz.CoverSourceRelease, musicbrainz.CoverSourceReleaseGroup:
	default:
		return fmt.Errorf("unknown cover source %q", value)
	}
	if !cs.set {
		*cs.sources = nil
		cs.set = true
	}
	*cs.sources = append(*cs.sources, source)
	return nil
}
func (cs *coverSourceParser) String() string {
	if cs.sources == nil {
		return ""
	}
	var parts []string
	for _, s := range *cs.sources {
		parts = append(parts, string(s))
	}
	return strings.Join(parts, ", ")
}

type coverUpgradeParser struct{ *wrtag.CoverUpgrade }

func (cu coverUpgradeParser) Set(value string) error {
	switch upgrade := wrtag.CoverUpgrade(value); upgrade {
	case wrtag.CoverUpgradeMissing, wrtag.CoverUpgradeAlways, wrtag.CoverUpgradeNever:
		*cu.CoverUpgrade = upgrade
		return nil
	}
	// backwards compat for when cover-upgrade was a bool, still set by older configs and env vars
	always, err := strconv.ParseBool(value)
	if err != nil {
		return fmt.Errorf("unknown cover upgrade %q", value)
	}
	*cu.CoverUpgrade = wrtag.CoverUpgradeMissing
	if always {
		*cu.CoverUpgrade = wrtag.CoverUpgradeAlways
	}
	return nil
}
func (cu coverUpgradeParser) String() string {
	if cu.CoverUpgrade == nil {
		return ""
	}
	return string(*cu.CoverUpgrade)
}

type rateLimitParser struct {
	l *rate.Limiter
}

func (rl rateLimitParser) Set(value string) error {
	dur, err := time.ParseDuration(value)
	if err != nil {
		return err
	}
	*rl.l = *rate.NewLimiter(rate.Every(dur), 1)
	return nil
}
func (rl *rateLimitParser) String() string {
	if rl.l == nil {
		return ""
	}
	dur := time.Duration((1.0 / float64(rl.l.Limit())) * float64(time.Second))
	if dur == 0 {
		return ""
	}
	return dur.String()
}

type sizeParser struct{ *int64 }

func (s sizeParser) Set(value string) error {
	value = strings.TrimSpace(value)
	for i, suffix := range sizeUnits {
		before, found := strings.CutSuffix(value, suffix)
		if found {
			n, err := strconv.ParseInt(strings.TrimSpace(before), 10, 64)
			if err != nil || n <= 0 {
				return errors.New("number must be a positive non-zero integer")
			}
			*s.int64 = n * sizeUnitBytes(i)
			return nil
		}
	}
	return errors.New("no valid size unit suffixed (B, KiB, MiB, GiB)")
}
func (s sizeParser) String() string {
	if s.int64 == nil {
		return ""
	}
	for i, suffix := range sizeUnits {
		if *s.int64%sizeUnitBytes(i) == 0 {
			return strconv.FormatInt(*s.int64/sizeUnitBytes(i), 10) + suffix
		}
	}
	return ""
}

var sizeUnits = [...]string{"GiB", "MiB", "KiB", "B"}

func sizeUnitBytes(i int) int64 {
	return 1 << (10 * (len(sizeUnits) - 1 - i))
}

type fileModeParser struct {
	m *os.FileMode
}

func (fm fileModeParser) Set(value string) error {
	mode, err := strconv.ParseInt(value, 8, 32)
	if err != nil {
		return err
	}
	*fm.m = os.FileMode(mode) //nolint:gosec
	return nil
}
func (fm *fileModeParser) String() string {
	if fm.m == nil {
		return ""
	}
	return fmt.Sprintf("%04o", *fm.m)
}

func OperationByName(name string, dryRun bool) (wrtag.FileSystemOperation, error) {
	switch name {
	case "copy":
		return wrtag.NewCopy(dryRun), nil
	case "move":
		return wrtag.NewMove(dryRun), nil
	case "reflink":
		return wrtag.NewReflink(dryRun), nil
	default:
		return nil, errors.New("unknown operation")
	}
}

// overridden in _unix.go to respect umask.
var defaultFileMode os.FileMode = 0666
