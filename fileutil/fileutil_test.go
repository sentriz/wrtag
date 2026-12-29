package fileutil_test

import (
	"io/fs"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.senan.xyz/wrtag/fileutil"
)

func TestSafePath(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hello", fileutil.SafePath("hello"))
	assert.Equal(t, "hello", fileutil.SafePath("hello/"))
	assert.Equal(t, "hello a", fileutil.SafePath("hello/a"))
	assert.Equal(t, "hello a", fileutil.SafePath("hello / a"))
	assert.Equal(t, "hello", fileutil.SafePath("hel\x00lo"))
	assert.Equal(t, "a b", fileutil.SafePath("a  b"))
	assert.Equal(t, "(2004) Kesto (234.484)", fileutil.SafePath("(2004) Kesto (234.48:4)"))
	assert.Equal(t, "01.33 Rahina I Mayhem I", fileutil.SafePath("01.33 Rähinä I Mayhem I"))
	assert.Equal(t, "50 C .flac", fileutil.SafePath("50 ¢.flac"))
	assert.Equal(t, "(2007)", fileutil.SafePath("(2007) ✝")) // need to fix this
}

func TestSafePathJapanese(t *testing.T) {
	t.Parallel()

	// Hepburn romanisation, not unidecode's character-by-character kana table.
	assert.Equal(t, "Wotamerongurupu", fileutil.SafePath("ウォーターメロングループ"))
	assert.Equal(t, "Japanizu Garu", fileutil.SafePath("ジャパニーズ・ガール"))
	assert.Equal(t, "Toibokkusu", fileutil.SafePath("といぼっくす"))
	assert.Equal(t, "Gyugyudondon", fileutil.SafePath("ぎゅぎゅどんどん"))
	assert.Equal(t, "Kyaripamyupamyu", fileutil.SafePath("きゃりーぱみゅぱみゅ"))
	assert.Equal(t, "Vaiorin", fileutil.SafePath("ヴァイオリン"))
	assert.Equal(t, "Kohi", fileutil.SafePath("コーヒー"))
	assert.Equal(t, "N'a", fileutil.SafePath("ンア"))

	// Kanji readings from KAKASI rather than unidecode's Mandarin pinyin.
	assert.Equal(t, "Yamashita Tatsurou", fileutil.SafePath("山下達郎"))
	assert.Equal(t, "Kishi Kaisen", fileutil.SafePath("起死開戦"))
	assert.Equal(t, "Fuyuu Kuukan", fileutil.SafePath("浮遊空間"))
	assert.Equal(t, "Muchitsujo-chaos-", fileutil.SafePath("無秩序-chaos-"))
	assert.Equal(t, "Kikuchi Momoko", fileutil.SafePath("菊池桃子"))

	// Chinese text containing kanji KAKASI cannot read falls back to unidecode pinyin.
	assert.Equal(t, "Zai Jian", fileutil.SafePath("再见"))
	assert.Equal(t, "Zhou Jie Lun", fileutil.SafePath("周杰伦"))
}

func TestSafePathUnicode(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hello", fileutil.SafePathUnicode("hello"))
	assert.Equal(t, "hello", fileutil.SafePathUnicode("hello/"))
	assert.Equal(t, "hello a", fileutil.SafePathUnicode("hello/a"))
	assert.Equal(t, "hello a", fileutil.SafePathUnicode("hello / a"))
	assert.Equal(t, "hello", fileutil.SafePathUnicode("hel\x00lo"))
	assert.Equal(t, "a b", fileutil.SafePathUnicode("a  b"))
	assert.Equal(t, "(2004) Kesto (234.484)", fileutil.SafePathUnicode("(2004) Kesto (234.48:4)"))
	assert.Equal(t, "01.33 Rähinä I Mayhem I", fileutil.SafePathUnicode("01.33 Rähinä I Mayhem I"))
	assert.Equal(t, "50 ¢.flac", fileutil.SafePathUnicode("50 ¢.flac"))
	assert.Equal(t, "(2007) ✝", fileutil.SafePathUnicode("(2007) ✝"))
	assert.Equal(t, "_", fileutil.SafePathUnicode(">///<"))
}

func TestTruncateFilename(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hello.flac", fileutil.TrimLength("hello.flac", 255))
	assert.Equal(t, "hello.flac", fileutil.TrimLength("hello.flac", 10))
	assert.Equal(t, "hell.flac", fileutil.TrimLength("hello.flac", 9))
	assert.Equal(t, "h.flac", fileutil.TrimLength("hello.flac", 6))
	assert.Equal(t, "hell", fileutil.TrimLength("hello.flac", 4))       // ext doesn't fit
	assert.Equal(t, "abc.flac", fileutil.TrimLength("abc def.flac", 8)) // trailing space trimmed

	long := strings.Repeat("a", 300) + ".flac"
	assert.Equal(t, strings.Repeat("a", 250)+".flac", fileutil.TrimLength(long, 255))

	assert.Equal(t, "äh", fileutil.TrimLength("ähnlich", 3)) // limit is bytes; ä is 2
	assert.Equal(t, "ä", fileutil.TrimLength("ähnlich", 2))

	// multi-byte runes count by their encoded size, as NAME_MAX does
	longUnicode := strings.Repeat("“", 100) + ".flac" // 300 bytes + ext
	trimmed := fileutil.TrimLength(longUnicode, 255)
	assert.LessOrEqual(t, len(trimmed), 255)
	assert.Equal(t, strings.Repeat("“", 83)+".flac", trimmed)

	// only the basename gets truncated, leading directories are left alone
	assert.Equal(t, "/very long dir name not truncated/hell.flac", fileutil.TrimLength("/very long dir name not truncated/hello.flac", 9))
}

func TestWalkLeaves(t *testing.T) {
	t.Parallel()

	var act []string
	require.NoError(t, fileutil.WalkLeaves("testdata/leaves", func(path string, d fs.DirEntry) error {
		act = append(act, path)
		return nil
	}))

	exp := []string{
		"testdata/leaves/b/a/b/c/leaf",
		"testdata/leaves/b/a/b/leaf",
		"testdata/leaves/b/d/b/c/leaf",
		"testdata/leaves/a/b/b/c/leaf",
		"testdata/leaves/a/d/b/c/leaf-a",
		"testdata/leaves/a/d/b/c/leaf-b",
		"testdata/leaves/a/d/b/c/leaf-c",
	}

	require.Len(t, act, len(exp))

	sort.Strings(act)
	sort.Strings(exp)
	require.Equal(t, exp, act)
}
