// Package musicbrainz provides a client for querying the MusicBrainz API.
// It supports searching for releases by various criteria and retrieving detailed
// release information including recordings, artists, labels, and genres.
package musicbrainz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/araddon/dateparse"
	"go.senan.xyz/wrtag/partialdate"
	"golang.org/x/time/rate"
)

var ErrNoResults = errors.New("no results")

type MBClient struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
}

func (c *MBClient) GetRelease(ctx context.Context, mbid string) (*Release, error) {
	urlV := url.Values{}
	urlV.Set("fmt", "json")
	urlV.Set("inc", "recordings artist-credits labels release-groups genres aliases recording-level-rels artist-rels isrcs work-level-rels work-rels")

	url, _ := url.Parse(joinPath(c.BaseURL, "release", mbid))
	url.RawQuery = urlV.Encode()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url.String(), nil)

	var sr Release
	if err := c.request(ctx, req, &sr); err != nil {
		return nil, fmt.Errorf("request release: %w", err)
	}

	return &sr, nil
}

type ReleaseQuery struct {
	MBReleaseID      string
	MBArtistID       string
	MBReleaseGroupID string

	Release      string
	Artist       string
	Date         partialdate.Date
	Format       string
	Label        string
	CatalogueNum string
	Barcode      string
	NumTracks    int
}

func (c *MBClient) SearchRelease(ctx context.Context, q ReleaseQuery) (*Release, error) {
	if uuidExpr.MatchString(q.MBReleaseID) {
		release, err := c.GetRelease(ctx, q.MBReleaseID)
		if err != nil {
			return nil, fmt.Errorf("get direct release: %w", err)
		}
		return release, nil
	}

	hits, err := c.SearchReleases(ctx, q, 1)
	if err != nil {
		return nil, err
	}
	releaseKey := hits[0]

	release, err := c.GetRelease(ctx, releaseKey.ID)
	if err != nil {
		return nil, fmt.Errorf("get release by mbid %s: %w", releaseKey.ID, err)
	}

	return release, nil
}

// ReleaseHit is one release a search found, with the search's own score (0 to 100).
type ReleaseHit struct {
	ID    string `json:"id"`
	Score int    `json:"score"`
}

// SearchReleases returns up to limit releases for the query, best first, so a
// caller can compare more than the first one with its files. ErrNoResults when
// there are none.
func (c *MBClient) SearchReleases(ctx context.Context, q ReleaseQuery, limit int) ([]ReleaseHit, error) {
	// https://beta.musicbrainz.org/doc/MusicBrainz_API/Search#Release

	var params []string
	if q.MBArtistID != "" {
		params = append(params, field("arid", q.MBArtistID))
	}
	if q.MBReleaseGroupID != "" {
		params = append(params, field("rgid", q.MBReleaseGroupID))
	}
	if q.Release != "" {
		params = append(params, field("release", strings.ToLower(q.Release)))
	}
	if q.Artist != "" {
		params = append(params, field("artist", strings.ToLower(q.Artist)))
	}
	if !q.Date.IsZero() {
		params = append(params, field("date", q.Date.String()))
	}
	if q.Format != "" {
		params = append(params, boostField(field("format", strings.ToLower(q.Format)), 3)) // boosted
	}
	if q.Label != "" {
		params = append(params, boostField(field("label", strings.ToLower(q.Label)), 3)) // boosted
	}
	if q.CatalogueNum != "" {
		params = append(params, boostField(field("catno", strings.ToLower(q.CatalogueNum)), 2)) // boosted
	}
	if q.Barcode != "" {
		params = append(params, boostField(field("barcode", q.Barcode), 5)) // boosted, unique per release
	}
	if q.NumTracks > 0 {
		params = append(params, boostField(field("tracks", q.NumTracks), 2)) // boosted
	}
	if len(params) == 0 {
		return nil, ErrNoResults
	}

	queryStr := strings.Join(params, " ")

	urlV := url.Values{}
	urlV.Set("fmt", "json")
	urlV.Set("limit", strconv.Itoa(limit))
	urlV.Set("query", queryStr)

	url, _ := url.Parse(joinPath(c.BaseURL, "release"))
	url.RawQuery = urlV.Encode()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url.String(), nil)

	var sr struct {
		Releases []ReleaseHit `json:"releases"`
	}
	if err := c.request(ctx, req, &sr); err != nil {
		return nil, fmt.Errorf("request release: %w", err)
	}
	if len(sr.Releases) == 0 {
		return nil, ErrNoResults
	}
	return sr.Releases, nil
}

func (c *MBClient) request(ctx context.Context, r *http.Request, dest any) error {
	if err := c.Limiter.Wait(ctx); err != nil {
		return err
	}

	r = r.WithContext(ctx)
	resp, err := c.HTTPClient.Do(r)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("musicbrainz returned non 2xx: %w", StatusError(resp.StatusCode))
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

type ArtistCredit struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
	Artist     Artist `json:"artist"`
}

type Artist struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	TypeID         string  `json:"type-id"`
	SortName       string  `json:"sort-name"`
	Type           string  `json:"type"`
	Genres         []Genre `json:"genres"`
	Disambiguation string  `json:"disambiguation"`
	Aliases        []Alias `json:"aliases"`
}

type Genre struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Disambiguation string `json:"disambiguation"`
	Count          int    `json:"count"`
}

type Alias struct {
	Locale   string `json:"locale"`
	Primary  bool   `json:"primary"`
	Ended    bool   `json:"ended"`
	Type     string `json:"type"`
	TypeID   string `json:"type-id"`
	Begin    any    `json:"begin"`
	Name     string `json:"name"`
	End      any    `json:"end"`
	SortName string `json:"sort-name"`
}

type Relation struct {
	TargetType      string   `json:"target-type"`
	TypeID          string   `json:"type-id"`
	SourceCredit    string   `json:"source-credit"`
	TargetCredit    string   `json:"target-credit"`
	AttributeIDs    struct{} `json:"attribute-ids"`
	Direction       string   `json:"direction"`
	Attributes      []any    `json:"attributes"`
	Type            string   `json:"type"`
	AttributeValues struct{} `json:"attribute-values"`
	Begin           any      `json:"begin"`
	End             any      `json:"end"`
	Ended           bool     `json:"ended"`
	Artist          Artist   `json:"artist"`
	Work            Work     `json:"work"`
}

type Track struct {
	ID        string `json:"id"`
	Length    int    `json:"length"`
	Recording struct {
		FirstReleaseDate string         `json:"first-release-date"`
		Genres           []Genre        `json:"genres"`
		Video            bool           `json:"video"`
		Disambiguation   string         `json:"disambiguation"`
		ID               string         `json:"id"`
		Length           int            `json:"length"`
		Title            string         `json:"title"`
		Artists          []ArtistCredit `json:"artist-credit"`
		Relations        []Relation     `json:"relations"`
		ISRCs            []string       `json:"isrcs"`
	} `json:"recording"`
	Number   string         `json:"number"`
	Position int            `json:"position"`
	Title    string         `json:"title"`
	Artists  []ArtistCredit `json:"artist-credit"`
}

type Work struct {
	Type           any        `json:"type"`
	Relations      []Relation `json:"relations"`
	Language       string     `json:"language"`
	Languages      []string   `json:"languages"`
	Disambiguation string     `json:"disambiguation"`
	Title          string     `json:"title"`
	Iswcs          []any      `json:"iswcs"`
	ID             string     `json:"id"`
	Attributes     []any      `json:"attributes"`
	TypeID         any        `json:"type-id"`
}

type Media struct {
	TrackOffset int     `json:"track-offset"`
	TrackCount  int     `json:"track-count"`
	Tracks      []Track `json:"tracks"`
	Pregap      *Track  `json:"pregap,omitempty"`
	Format      string  `json:"format"`
	FormatID    string  `json:"format-id"`
	Title       string  `json:"title"`
	Position    int     `json:"position"`
}

type LabelInfo struct {
	Label         Label  `json:"label"`
	CatalogNumber string `json:"catalog-number"`
}

type Label struct {
	LabelCode      any     `json:"label-code"`
	Type           string  `json:"type"`
	Disambiguation string  `json:"disambiguation"`
	SortName       string  `json:"sort-name"`
	TypeID         string  `json:"type-id"`
	Genres         []Genre `json:"genres"`
	ID             string  `json:"id"`
	Name           string  `json:"name"`
}

type Release struct {
	Title              string `json:"title"`
	ID                 string `json:"id"`
	TextRepresentation struct {
		Language string `json:"language"`
		Script   string `json:"script"`
	} `json:"text-representation"`
	StatusID        string  `json:"status-id"`
	ASIN            string  `json:"asin"`
	Genres          []Genre `json:"genres"`
	Country         string  `json:"country"`
	Barcode         string  `json:"barcode"`
	Disambiguation  string  `json:"disambiguation"`
	Packaging       string  `json:"packaging"`
	CoverArtArchive struct {
		Artwork  bool `json:"artwork"`
		Front    bool `json:"front"`
		Darkened bool `json:"darkened"`
		Back     bool `json:"back"`
		Count    int  `json:"count"`
	} `json:"cover-art-archive"`
	Artists       []ArtistCredit `json:"artist-credit"`
	Date          AnyDate        `json:"date"`
	Quality       string         `json:"quality"`
	Media         []Media        `json:"media"`
	Status        string         `json:"status"`
	ReleaseGroup  ReleaseGroup   `json:"release-group"`
	ReleaseEvents []struct {
		Area struct {
			ID             string   `json:"id"`
			Name           string   `json:"name"`
			Iso31661Codes  []string `json:"iso-3166-1-codes"`
			TypeID         any      `json:"type-id"`
			SortName       string   `json:"sort-name"`
			Disambiguation string   `json:"disambiguation"`
			Type           any      `json:"type"`
		} `json:"area"`
		Date AnyDate `json:"date"`
	} `json:"release-events"`
	PackagingID string      `json:"packaging-id"`
	LabelInfo   []LabelInfo `json:"label-info"`
	Aliases     []Alias     `json:"aliases"`
}

type ReleaseGroup struct {
	FirstReleaseDate AnyDate                     `json:"first-release-date"`
	Genres           []Genre                     `json:"genres"`
	PrimaryTypeID    string                      `json:"primary-type-id"`
	Disambiguation   string                      `json:"disambiguation"`
	Artists          []ArtistCredit              `json:"artist-credit"`
	SecondaryTypeIDs []any                       `json:"secondary-type-ids"`
	PrimaryType      ReleaseGroupPrimaryType     `json:"primary-type"`
	ID               string                      `json:"id"`
	SecondaryTypes   []ReleaseGroupSecondaryType `json:"secondary-types"`
	Title            string                      `json:"title"`
	Aliases          []Alias                     `json:"aliases"`
}

type ReleaseGroupPrimaryType string

const (
	Album     ReleaseGroupPrimaryType = "Album"
	Single    ReleaseGroupPrimaryType = "Single"
	EP        ReleaseGroupPrimaryType = "EP"
	Broadcast ReleaseGroupPrimaryType = "Broadcast"
	Other     ReleaseGroupPrimaryType = "Other"
)

type ReleaseGroupSecondaryType string

const (
	AudioDrama     ReleaseGroupSecondaryType = "Audio drama"
	Audiobook      ReleaseGroupSecondaryType = "Audiobook"
	Compilation    ReleaseGroupSecondaryType = "Compilation"
	Demo           ReleaseGroupSecondaryType = "Demo"
	DJMix          ReleaseGroupSecondaryType = "DJ-mix"
	FieldRecording ReleaseGroupSecondaryType = "Field recording"
	Interview      ReleaseGroupSecondaryType = "Interview"
	Live           ReleaseGroupSecondaryType = "Live"
	MixtapeStreet  ReleaseGroupSecondaryType = "Mixtape/Street"
	Remix          ReleaseGroupSecondaryType = "Remix"
	Soundtrack     ReleaseGroupSecondaryType = "Soundtrack"
	Spokenword     ReleaseGroupSecondaryType = "Spokenword"
)

func ArtistsNames(credits []ArtistCredit) []string {
	var r []string
	for _, c := range credits {
		r = append(r, c.Artist.Name)
	}
	return r
}
func ArtistsString(credits []ArtistCredit) string {
	return joinCredits(ArtistsNames(credits), credits)
}

func ArtistsEnNames(credits []ArtistCredit) []string {
	var r []string
	for _, c := range credits {
		r = append(r, artistEnName(c.Artist))
	}
	return r
}
func ArtistsEnString(credits []ArtistCredit) string {
	return joinCredits(ArtistsEnNames(credits), credits)
}

func ArtistsCreditNames(credits []ArtistCredit) []string {
	var r []string
	for _, c := range credits {
		r = append(r, c.Name)
	}
	return r
}
func ArtistsCreditString(credits []ArtistCredit) string {
	return joinCredits(ArtistsCreditNames(credits), credits)
}

func ArtistsSortNames(credits []ArtistCredit) []string {
	var r []string
	for _, c := range credits {
		r = append(r, c.Artist.SortName)
	}
	return r
}
func ArtistsSortString(credits []ArtistCredit) string {
	return joinCredits(ArtistsSortNames(credits), credits)
}

func ReleaseEnTitle(release Release) string {
	return enName(release.Title, release.Aliases)
}

func ReleaseGroupEnTitle(rg ReleaseGroup) string {
	return enName(rg.Title, rg.Aliases)
}

func ReleaseOrGroupEnTitle(release Release) string {
	if t := ReleaseEnTitle(release); isLatin(t) {
		return t
	}
	if t := ReleaseGroupEnTitle(release.ReleaseGroup); t != "" && isLatin(t) {
		return t
	}
	return release.Title
}

func ReleaseDisambiguation(release Release) string {
	var parts []string
	if release.ReleaseGroup.Disambiguation != "" {
		parts = append(parts, release.ReleaseGroup.Disambiguation)
	}
	if release.Disambiguation != "" {
		parts = append(parts, release.Disambiguation)
	}
	return strings.Join(parts, ", ")
}

func joinCredits(names []string, credits []ArtistCredit) string {
	var sb strings.Builder
	for i, c := range credits {
		sb.WriteString(names[i])
		sb.WriteString(c.JoinPhrase)
	}
	return sb.String()
}

func artistEnName(artist Artist) string {
	if name := enName(artist.Name, artist.Aliases); name != artist.Name {
		return name
	}
	// For kanji-only names with no English alias, the sort name is usually the
	// romanised reading ("Yamashita, Tatsuro"). Kana names keep the Hepburn
	// fallback in safepath, since their sort name is often a loose translation.
	if containsHan(artist.Name) && artist.SortName != "" && isLatin(artist.SortName) {
		return displaySortName(artist.SortName)
	}
	return artist.Name
}

func displaySortName(sortName string) string {
	if last, first, ok := strings.Cut(sortName, ", "); ok {
		return first + " " + last
	}
	return sortName
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// enName returns the English locale alias for a name that isn't already in a Latin script,
// eg "二度寝" -> "Nidone". Names already in a Latin script are returned as-is, since their
// English aliases are often unwanted expansions eg. "James Brown" -> "James Joseph Brown".
// Legal name aliases are only used if there's no other, so an artist isn't renamed to their birth name.
// MusicBrainz doesn't tell us the locale of the name, so we guess by looking at the alphabet used.
func enName(name string, aliases []Alias) string {
	if isLatin(name) {
		return name
	}
	for _, legalName := range []bool{false, true} {
		for _, a := range aliases {
			if isEnLocale(a.Locale) && a.Primary && !a.Ended && (a.Type == aliasTypeLegalName) == legalName {
				return a.Name
			}
		}
		for _, a := range aliases {
			if isEnLocale(a.Locale) && !a.Ended && (a.Type == aliasTypeLegalName) == legalName {
				return a.Name
			}
		}
	}
	return name
}

const enLocale = "en"

const aliasTypeLegalName = "Legal name"

func isEnLocale(locale string) bool {
	return locale == enLocale || strings.HasPrefix(locale, enLocale+"_")
}

// https://musicbrainz.org/artist/89ad4ac3-39f7-470e-963a-56509c5463
// https://musicbrainz.org/tag/special%20purpose
const variousArtistsMBID = "89ad4ac3-39f7-470e-963a-56509c546377"

func IsCompilation(rg ReleaseGroup) bool {
	return slices.ContainsFunc(rg.Artists, func(ac ArtistCredit) bool {
		return ac.Artist.ID == variousArtistsMBID
	})
}

func AnyGenres(release *Release) (genres []Genre) {
	defer func() {
		genres = mergeAndSortGenres(genres)
	}()

	// try release and artist first
	genres = append(genres, release.Genres...)
	genres = append(genres, release.ReleaseGroup.Genres...)
	for _, media := range release.Media {
		for _, t := range media.Tracks {
			genres = append(genres, t.Recording.Genres...)
		}
	}

	// add some artist genres too
	for _, a := range release.Artists {
		genres = append(genres, a.Artist.Genres...)
	}
	for _, a := range release.ReleaseGroup.Artists {
		genres = append(genres, a.Artist.Genres...)
	}
	if len(genres) > 0 {
		return genres
	}

	// fallback to label
	for _, l := range release.LabelInfo {
		genres = append(genres, l.Label.Genres...)
	}
	return genres
}

func AnyLabelInfo(release *Release) LabelInfo {
	if len(release.LabelInfo) > 0 {
		return release.LabelInfo[0]
	}
	return LabelInfo{}
}

func AnyMedia(release *Release) Media {
	if len(release.Media) > 0 {
		return release.Media[0]
	}
	return Media{}
}

type AnyDate struct {
	partialdate.Date
}

func (ad *AnyDate) UnmarshalJSON(data []byte) error {
	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return err
	}
	if str == "" {
		return nil
	}
	layout, err := dateparse.ParseFormat(str)
	if err != nil {
		return fmt.Errorf("parse format: %w", err)
	}
	ad.Date, err = partialdate.Parse(layout, str)
	if err != nil {
		return fmt.Errorf("parse date: %w", err)
	}
	return nil
}

func mergeAndSortGenres(genres []Genre) []Genre {
	genreIDs := map[string]Genre{}
	for _, g := range genres {
		if _, ok := genreIDs[g.ID]; !ok {
			genreIDs[g.ID] = g
			continue
		}
		f := genreIDs[g.ID]
		f.Count += g.Count
		genreIDs[g.ID] = f
	}
	var out []Genre
	for _, g := range genreIDs {
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b Genre) int {
		return cmp.Or(
			cmp.Compare(b.Count, a.Count),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return out
}

// https://lucene.apache.org/core/7_7_2/queryparser/org/apache/lucene/queryparser/classic/package-summary.html#Escaping_Special_Characters
var escapeLucene *strings.Replacer

func init() {
	var pairs []string
	for _, c := range []string{`&&`, `||`, `+`, `-`, `!`, `(`, `)`, `{`, `}`, `[`, `]`, `^`, `"`, `~`, `*`, `?`, `:`, `\`, `/`} {
		pairs = append(pairs, c, `\`+c)
	}
	escapeLucene = strings.NewReplacer(pairs...)
}

func field(k string, v any) string {
	vstr := fmt.Sprint(v)
	vstr = escapeLucene.Replace(vstr)
	return fmt.Sprintf("%s:(%v)", k, vstr)
}

func boostField(f string, boost float64) string {
	b := strconv.FormatFloat(boost, 'f', -1, 64) // no trailing .0
	f += "^" + b
	return f
}

func joinPath(base string, p ...string) string {
	r, _ := url.JoinPath(base, p...)
	return r
}

var uuidExpr = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isLatin(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) {
			continue
		}
		if !unicode.In(r, unicode.Latin) {
			return false
		}
	}
	return true
}
