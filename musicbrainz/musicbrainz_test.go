package musicbrainz

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestUUID(t *testing.T) {
	t.Parallel()

	assert.False(t, uuidExpr.MatchString(""))
	assert.False(t, uuidExpr.MatchString("123"))
	assert.False(t, uuidExpr.MatchString("uhh dd720ac8-1c68-4484-abb7-0546413a55e3"))
	assert.True(t, uuidExpr.MatchString("dd720ac8-1c68-4484-abb7-0546413a55e3"))
	assert.True(t, uuidExpr.MatchString("DD720AC8-1C68-4484-ABB7-0546413A55E3"))
}

func TestMergeAndSortGenres(t *testing.T) {
	t.Parallel()

	require.Equal(t,
		[]Genre{
			{ID: "a psychedelic", Name: "a psychedelic", Count: 3},
			{ID: "psy trance", Name: "psy trance", Count: 3},
			{ID: "techno", Name: "techno", Count: 2},
			{ID: "electronic a", Name: "electronic a", Count: 1},
			{ID: "electronic b", Name: "electronic b", Count: 1},
		},
		mergeAndSortGenres([]Genre{
			{ID: "electronic b", Name: "electronic b", Count: 1},
			{ID: "electronic a", Name: "electronic a", Count: 1},
			{ID: "psy trance", Name: "psy trance", Count: 3},
			{ID: "a psychedelic", Name: "a psychedelic", Count: 2},
			{ID: "a psychedelic", Name: "a psychedelic", Count: 1},
			{ID: "techno", Name: "techno", Count: 2},
		}),
	)
}

func TestArtists(t *testing.T) {
	t.Parallel()

	// 菊池桃子 has an English alias; Madonna is already Latin so its expansion alias is ignored.
	credits := []ArtistCredit{
		{Name: "桃子", JoinPhrase: " & ", Artist: Artist{
			Name:     "菊池桃子",
			SortName: "Kikuchi, Momoko",
			Aliases:  []Alias{{Name: "Momoko Kikuchi", Locale: "en"}},
		}},
		{Name: "Madonna", Artist: Artist{
			Name:     "Madonna",
			SortName: "Madonna",
			Aliases:  []Alias{{Name: "Madonna Louise Ciccone", Locale: "en"}},
		}},
	}

	assert.Equal(t, []string{"菊池桃子", "Madonna"}, ArtistsNames(credits))
	assert.Equal(t, "菊池桃子 & Madonna", ArtistsString(credits))
	assert.Equal(t, []string{"Momoko Kikuchi", "Madonna"}, ArtistsEnNames(credits))
	assert.Equal(t, "Momoko Kikuchi & Madonna", ArtistsEnString(credits))
	assert.Equal(t, []string{"桃子", "Madonna"}, ArtistsCreditNames(credits))
	assert.Equal(t, "桃子 & Madonna", ArtistsCreditString(credits))
	assert.Equal(t, []string{"Kikuchi, Momoko", "Madonna"}, ArtistsSortNames(credits))
	assert.Equal(t, "Kikuchi, Momoko & Madonna", ArtistsSortString(credits))
}

func TestArtistsEnNamesLegalName(t *testing.T) {
	t.Parallel()

	legal := Alias{Name: "Hanako Yamada", Locale: "en", Type: "Legal name"}
	legalPrimary := Alias{Name: "Hanako Yamada", Locale: "en", Type: "Legal name", Primary: true}
	stage := Alias{Name: "Hoshizora Hana", Locale: "en", Type: "Artist name"}

	enNames := func(name string, aliases ...Alias) []string {
		return ArtistsEnNames([]ArtistCredit{{Artist: Artist{Name: name, Aliases: aliases}}})
	}

	assert.Equal(t, []string{"Hanako Yamada"}, enNames("星空はな", legal))
	assert.Equal(t, []string{"Hanako Yamada"}, enNames("星空はな", legalPrimary))
	assert.Equal(t, []string{"Hoshizora Hana"}, enNames("星空はな", legalPrimary, stage))
	assert.Equal(t, []string{"Hoshizora Hana"}, enNames("Hoshizora Hana", legalPrimary))
}

func TestReleaseEnTitle(t *testing.T) {
	t.Parallel()
	release := Release{Title: "二度寝", Aliases: []Alias{{Name: "Nidone", Locale: "en"}}}
	assert.Equal(t, "Nidone", ReleaseEnTitle(release))
}

func TestReleaseGroupEnTitle(t *testing.T) {
	t.Parallel()
	rg := ReleaseGroup{Title: "二度寝", Aliases: []Alias{{Name: "Nidone", Locale: "en"}}}
	assert.Equal(t, "Nidone", ReleaseGroupEnTitle(rg))
}

func TestReleaseOrGroupEnTitle(t *testing.T) {
	t.Parallel()
	// the release has no alias, so the English title comes from the release group (#137)
	var release Release
	release.Title = "二度寝"
	release.ReleaseGroup.Title = "二度寝"
	release.ReleaseGroup.Aliases = []Alias{{Name: "Nidone", Locale: "en"}}
	assert.Equal(t, "Nidone", ReleaseOrGroupEnTitle(release))
}

func TestSearchReleases(t *testing.T) {
	t.Parallel()

	var limit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit = r.URL.Query().Get("limit")
		_, _ = fmt.Fprint(w, `{"releases": [{"id": "a", "score": 100}, {"id": "", "score": 90}, {"id": "b", "score": 80}]}`)
	}))
	t.Cleanup(srv.Close)
	client := &MBClient{BaseURL: srv.URL, HTTPClient: srv.Client(), Limiter: rate.NewLimiter(rate.Inf, 1)}

	hits, err := client.SearchReleases(t.Context(), ReleaseQuery{Release: "album"}, 5)
	require.NoError(t, err)
	assert.Equal(t, "5", limit)
	assert.Equal(t, []ReleaseHit{{ID: "a", Score: 100}, {ID: "b", Score: 80}}, hits)

	_, err = client.SearchReleases(t.Context(), ReleaseQuery{}, 5)
	assert.ErrorIs(t, err, ErrNoResults)
}
