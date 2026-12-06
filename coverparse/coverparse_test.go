package coverparse_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.senan.xyz/wrtag/coverparse"
)

func TestIsCover(t *testing.T) {
	t.Parallel()

	assert.True(t, coverparse.IsCover("folder.PNG"))
	assert.True(t, coverparse.IsCover("folder.Jpg"))
	assert.True(t, coverparse.IsCover("folder.bmp"))
	assert.False(t, coverparse.IsCover("folder.ok"))
	assert.False(t, coverparse.IsCover("folder"))
	assert.False(t, coverparse.IsCover("spectrogram.png"))
	assert.False(t, coverparse.IsCover("01.flac.Spectrogram.jpg"))
	assert.True(t, coverparse.IsCover("Artist - Album. 2CD (2025).jpg"))
}

func TestSelection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		covers   []string
		expected string
	}{
		{
			name:     "empty covers slice",
			covers:   []string{},
			expected: "",
		},
		{
			name:     "without keywords or numbers case sensitive",
			covers:   []string{"Cover1.jpg", "cover2.png"},
			expected: "Cover1.jpg",
		},
		{
			name:     "without keywords or numbers",
			covers:   []string{"cover1.jpg", "cover2.png"},
			expected: "cover1.jpg",
		},
		{
			name:     "with keywords and numbers",
			covers:   []string{"cover12.jpg", "cover2.png", "special_cover1.jpg"},
			expected: "special_cover1.jpg",
		},
		{
			name:     "with keywords and numbers with type prio",
			covers:   []string{"cover12.jpg", "cover3.png", "back1.png", "special_cover2.jpg"},
			expected: "special_cover2.jpg",
		},
		{
			name:     "with keywords and numbers with type prio and filetype",
			covers:   []string{"cover12.jpg", "cover3.png", "back1.png", "back.png", "special_cover2.jpg", "special_cover2.png"},
			expected: "special_cover2.png",
		},
		{
			name:     "with keywords but without numbers",
			covers:   []string{"cover12.jpg", "cover_keyword.png"},
			expected: "cover_keyword.png",
		},
		{
			name:     "without keywords but with numbers",
			covers:   []string{"cover1.jpg", "cover12.png"},
			expected: "cover1.jpg",
		},
		{
			name:     "with same highest score",
			covers:   []string{"cover1.jpg", "cover2.jpg", "cover_special.jpg"},
			expected: "cover_special.jpg",
		},
		{
			name:     "folder vs cd",
			covers:   []string{"CD.jpg", "folder.jpg"},
			expected: "folder.jpg",
		},
		{
			name: "cds",
			covers: []string{
				"cd 2/cover art file A10 01.png",
				"cd 2/cover art file A10 01.png",
				"cd 1/cover art file A10 01.png",
				"cd 1/cover art file A10 02.png",
				"cd 2/album art file A10 01.png",
				"cd 2/album art file A10 01.png",
				"cd 1/album art file A10 01.png",
				"cd 1/album art file A10 02.png",
				"cd 1/album art file A10 02",
			},
			expected: "cd 1/cover art file A10 01.png",
		},
		{
			name:     "cover vs spec",
			covers:   []string{"spectrogram.png", "cover.jpg"},
			expected: "cover.jpg",
		},
		// https://github.com/sentriz/gonic/issues/594
		{
			name:     "big num",
			covers:   []string{"cover 54726004201008202314524616977775956.png", "cover.jpg"},
			expected: "cover.jpg",
		},
		{
			name: "album cover among track spectrograms",
			covers: []string{
				"06.flac.Spectrogram.jpg",
				"05.flac.Spectrogram.jpg",
				"02.flac.Spectrogram.jpg",
				"Artist - Album. 2CD (2025).jpg",
			},
			expected: "Artist - Album. 2CD (2025).jpg",
		},
		{
			name: "front among artwork with keyword in album name",
			covers: []string{
				"folder.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Back.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Booklet01.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-CD.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Digipak-Outside.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Front.jpg",
				"Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Inside01.jpg",
			},
			expected: "Pink Floyd_-_Wish You Were Here [Discovery #09]_-_00_-_Artwork-Front.jpg",
		},
		{
			name: "scan vs back with keyword in album name",
			covers: []string{
				"Back - Discovery.jpg",
				"Scan - Discovery.jpg",
			},
			expected: "Scan - Discovery.jpg",
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var s string
			for _, c := range test.covers {
				s = coverparse.BestBetween(s, c)
			}
			if s != test.expected {
				t.Errorf("with covers %v expected %q got %q", test.covers, test.expected, s)
			}
		})
	}
}

// thanks to @heimoshuiyu for orignal test cases
// https://github.com/sentriz/gonic/pull/516
func TestCoverSorting(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		expected []string
	}{
		{
			name:     "basic front and back",
			expected: []string{"front.png", "back.png"},
		},
		{
			name:     "numerical front order",
			expected: []string{"front 9 1.png", "front 10 2.png"},
		},
		{
			name:     "mixed types",
			expected: []string{"front.png", "cover.jpg", "album 3.png"},
		},
		{
			name:     "different art types",
			expected: []string{"folder.bmp", "albumart 2.png", "scan 1.jpg"},
		},
		{
			name:     "same prefix with different numbers",
			expected: []string{"front 9 4.png", "front 10 2.png", "front 10 3.png"},
		},
		{
			name:     "different file extensions",
			expected: []string{"front 9 1.png", "front 10 2.png", "front 10 2.jpeg"},
		},
		{
			name:     "various cover types",
			expected: []string{"cover.png", "front.jpg", "folder.bmp", "albumart 1.gif"},
		},
		{
			name:     "ignored art types",
			expected: []string{"album.png", "artist.png", "back.jpg"},
		},
		{
			name:     "same art type with numbers",
			expected: []string{"scan 1.gif", "scan 2.jpg", "scan 10.png"},
		},
		{
			name:     "sequential covers",
			expected: []string{"cover 1.png", "cover 2.jpg", "cover 3.png"},
		},
		{
			name:     "cd directories order",
			expected: []string{"CD 1/front.png", "CD 2/front.png"},
		},
		{
			name:     "cd directories reverse order",
			expected: []string{"CD 1/front.png", "CD 2/front.png"},
		},
		{
			name:     "multiple files in each cd",
			expected: []string{"CD 1/front 1.png", "CD 1/front 2.png", "CD 2/front 1.png", "CD 2/front 2.png"},
		},
		{
			name:     "front and back in each cd",
			expected: []string{"CD 1/front.png", "CD 2/front.png", "CD 1/back.png", "CD 2/back.png"},
		},
		{
			name:     "numerical front order in cds",
			expected: []string{"CD 1/front 9 1.png", "CD 1/front 10 2.png", "CD 2/front 9 1.png", "CD 2/front 10 2.png"},
		},
		{
			name:     "different file extensions in cds",
			expected: []string{"CD 1/front 9 1.png", "CD 1/front 10 2.png", "CD 2/front 9 1.png", "CD 2/front 10 2.jpeg"},
		},
		{
			name:     "various cover types in cds",
			expected: []string{"CD 1/cover.png", "CD 1/front.jpg", "CD 2/cover.png", "CD 2/front.jpg"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := rand.New(rand.NewPCG(1, 2))

			inp := slices.Clone(tc.expected)
			r.Shuffle(len(inp), func(i, j int) {
				inp[i], inp[j] = inp[j], inp[i]
			})

			slices.SortStableFunc(inp, coverparse.Compare)

			if !slices.Equal(inp, tc.expected) {
				t.Errorf("expected %q got %q", tc.expected, inp)
			}
		})
	}
}
