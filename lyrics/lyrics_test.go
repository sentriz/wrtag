package lyrics_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/lyrics"
	"golang.org/x/time/rate"
)

//go:embed testdata
var responses embed.FS

func TestMusixmatch(t *testing.T) {
	t.Parallel()

	var src lyrics.Musixmatch
	src.HTTPClient = fsClient(responses, "testdata/musixmatch")
	src.Limiter = rate.NewLimiter(rate.Inf, 0)

	resp, err := src.Search(t.Context(), "Artist", "Song", 0)
	require.NoError(t, err)
	assert.Contains(t, resp, "\nLine 1\n")
	assert.Contains(t, resp, "\nLine 2\n")
	assert.Contains(t, resp, "\nLine 3\n")
	assert.NotContains(t, resp, "Sidebar")

	resp, err = src.Search(t.Context(), "Artist", "Missing", 0)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
	assert.Empty(t, resp)

	// instrumental
	resp, err = src.Search(t.Context(), "Artist", "Instrumental", 0)
	require.NoError(t, err)
	assert.Empty(t, resp)
}

func TestGenius(t *testing.T) {
	t.Parallel()

	var src lyrics.Genius
	src.HTTPClient = fsClient(responses, "testdata/genius")
	src.Limiter = rate.NewLimiter(rate.Inf, 0)

	resp, err := src.Search(t.Context(), "artist", "song", 0)
	require.NoError(t, err)

	assert.Contains(t, resp, "\nLine 1\n")
	assert.Contains(t, resp, "\nLine 2\n")
	assert.Contains(t, resp, "\nLine 3\n")
	assert.NotContains(t, resp, "Footer")

	// assert it's one line, even though there's a link
	assert.Contains(t, resp, "[Verse 1: Artist]\n")

	resp, err = src.Search(t.Context(), "artist", "missing", 0)
	require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
	assert.Empty(t, resp)

	// instrumental
	resp, err = src.Search(t.Context(), "artist", "instrumental", 0)
	require.NoError(t, err)
	assert.Empty(t, resp)
}

func TestGeniusSplitContainers(t *testing.T) {
	t.Parallel()

	var src lyrics.Genius
	src.HTTPClient = fsClient(responses, "testdata/genius")
	src.Limiter = rate.NewLimiter(rate.Inf, 0)

	resp, err := src.Search(t.Context(), "test artist", "split song", 0)
	require.NoError(t, err)

	// every lyrics container is read, and the page header is left out
	assert.Equal(t, "[Verse 1]\nFirst block line one\nFirst block line two\n[Verse 2]\nSecond block line one\nSecond block line two", resp)
}

func TestMultiSource(t *testing.T) {
	t.Parallel()

	t.Run("falls through track not found and finds lyrics", func(t *testing.T) {
		t.Parallel()

		src1 := &fakeSource{err: lyrics.ErrTrackNotFound}
		src2 := &fakeSource{lyrics: "some lyrics"}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.NoError(t, err)
		assert.Equal(t, "some lyrics", resp)
		assert.True(t, src2.called)
	})

	t.Run("propagates transient error immediately", func(t *testing.T) {
		t.Parallel()

		err1 := errors.New("source 1 failed")
		src1 := &fakeSource{err: err1}
		src2 := &fakeSource{lyrics: "later"}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.ErrorIs(t, err, err1)
		assert.Empty(t, resp)
		assert.False(t, src2.called)
	})

	t.Run("propagates context cancellation immediately", func(t *testing.T) {
		t.Parallel()

		src1 := &fakeSource{err: context.Canceled}
		src2 := &fakeSource{lyrics: "later"}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, resp)
		assert.False(t, src2.called)
	})

	t.Run("stops when track has no lyrics", func(t *testing.T) {
		t.Parallel()

		src1 := &fakeSource{}
		src2 := &fakeSource{lyrics: "later lyrics"}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.NoError(t, err)
		assert.Empty(t, resp)
		assert.False(t, src2.called)
	})

	t.Run("returns not found when all sources miss", func(t *testing.T) {
		t.Parallel()

		src1 := &fakeSource{err: lyrics.ErrTrackNotFound}
		src2 := &fakeSource{err: lyrics.ErrTrackNotFound}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
		assert.Empty(t, resp)
	})

	t.Run("stops at first source with lyrics", func(t *testing.T) {
		t.Parallel()

		src1 := &fakeSource{lyrics: "first"}
		src2 := &fakeSource{lyrics: "later"}

		resp, err := (lyrics.MultiSource{src1, src2}).Search(t.Context(), "", "", 0)
		require.NoError(t, err)
		assert.Equal(t, "first", resp)
		assert.False(t, src2.called)
	})
}

func fsClient(fsys fs.FS, sub string) *http.Client {
	fsys, err := fs.Sub(fsys, sub)
	if err != nil {
		panic(err)
	}
	var c http.Client
	c.Transport = http.NewFileTransportFS(fsys)
	return &c
}

type fakeSource struct {
	lyrics string
	err    error
	called bool
}

func (f *fakeSource) Search(ctx context.Context, artist, song string, duration time.Duration) (string, error) {
	f.called = true
	return f.lyrics, f.err
}

// Genius writes names without accents, and pages begin with a capital letter
// whatever the script.
func TestGeniusNames(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		artist, song string
		want         []string
	}{
		"plain":           {"The Band", "Song", []string{"/The-band-song-lyrics"}},
		"accent in front": {"Ólafur Arnalds", "So Far", []string{"/Olafur-arnalds-so-far-lyrics", "/Ólafur-arnalds-so-far-lyrics"}},
		"accent inside":   {"Die Ärzte", "Schrei", []string{"/Die-arzte-schrei-lyrics", "/Die-ärzte-schrei-lyrics"}},
		"another script":  {"кино", "Звезда", []string{"/Кино-звезда-lyrics"}},
		"no name":         {"", "", []string{"/--lyrics"}},
		"percent sign":    {"100% Wolf", "Song", []string{"/100-wolf-song-lyrics"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var got []string
			var src lyrics.Genius
			src.Limiter = rate.NewLimiter(rate.Inf, 0)
			src.HTTPClient = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				got = append(got, r.URL.Path)
				return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
			})}

			_, err := src.Search(t.Context(), tc.artist, tc.song, 0)
			require.ErrorIs(t, err, lyrics.ErrTrackNotFound)
			assert.Equal(t, tc.want, got)
		})
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
