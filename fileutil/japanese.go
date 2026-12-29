package fileutil

import (
	"strings"
	"sync"
	"unicode"

	"github.com/sarumaj/go-kakasi"
)

// kanaBase maps a single hiragana rune to its Hepburn romanisation.
// Katakana is normalised to hiragana before lookup.
var kanaBase = map[rune]string{
	'あ': "a", 'い': "i", 'う': "u", 'え': "e", 'お': "o",
	'か': "ka", 'き': "ki", 'く': "ku", 'け': "ke", 'こ': "ko",
	'さ': "sa", 'し': "shi", 'す': "su", 'せ': "se", 'そ': "so",
	'た': "ta", 'ち': "chi", 'つ': "tsu", 'て': "te", 'と': "to",
	'な': "na", 'に': "ni", 'ぬ': "nu", 'ね': "ne", 'の': "no",
	'は': "ha", 'ひ': "hi", 'ふ': "fu", 'へ': "he", 'ほ': "ho",
	'ま': "ma", 'み': "mi", 'む': "mu", 'め': "me", 'も': "mo",
	'や': "ya", 'ゆ': "yu", 'よ': "yo",
	'ら': "ra", 'り': "ri", 'る': "ru", 'れ': "re", 'ろ': "ro",
	'わ': "wa", 'ゐ': "wi", 'ゑ': "we", 'を': "o",
	'が': "ga", 'ぎ': "gi", 'ぐ': "gu", 'げ': "ge", 'ご': "go",
	'ざ': "za", 'じ': "ji", 'ず': "zu", 'ぜ': "ze", 'ぞ': "zo",
	'だ': "da", 'ぢ': "ji", 'づ': "zu", 'で': "de", 'ど': "do",
	'ば': "ba", 'び': "bi", 'ぶ': "bu", 'べ': "be", 'ぼ': "bo",
	'ぱ': "pa", 'ぴ': "pi", 'ぷ': "pu", 'ぺ': "pe", 'ぽ': "po",
	'ゔ': "vu",
	'ぁ': "a", 'ぃ': "i", 'ぅ': "u", 'ぇ': "e", 'ぉ': "o",
	'ゃ': "ya", 'ゅ': "yu", 'ょ': "yo", 'ゎ': "wa",
	'ゕ': "ka", 'ゖ': "ke",
}

// kanaCombos maps a base kana followed by a small kana to its Hepburn digraph.
var kanaCombos = map[[2]rune]string{
	{'き', 'ゃ'}: "kya", {'き', 'ゅ'}: "kyu", {'き', 'ょ'}: "kyo",
	{'し', 'ゃ'}: "sha", {'し', 'ゅ'}: "shu", {'し', 'ょ'}: "sho", {'し', 'ぇ'}: "she",
	{'ち', 'ゃ'}: "cha", {'ち', 'ゅ'}: "chu", {'ち', 'ょ'}: "cho", {'ち', 'ぇ'}: "che",
	{'に', 'ゃ'}: "nya", {'に', 'ゅ'}: "nyu", {'に', 'ょ'}: "nyo",
	{'ひ', 'ゃ'}: "hya", {'ひ', 'ゅ'}: "hyu", {'ひ', 'ょ'}: "hyo",
	{'み', 'ゃ'}: "mya", {'み', 'ゅ'}: "myu", {'み', 'ょ'}: "myo",
	{'り', 'ゃ'}: "rya", {'り', 'ゅ'}: "ryu", {'り', 'ょ'}: "ryo",
	{'ぎ', 'ゃ'}: "gya", {'ぎ', 'ゅ'}: "gyu", {'ぎ', 'ょ'}: "gyo",
	{'じ', 'ゃ'}: "ja", {'じ', 'ゅ'}: "ju", {'じ', 'ょ'}: "jo", {'じ', 'ぇ'}: "je",
	{'ぢ', 'ゃ'}: "ja", {'ぢ', 'ゅ'}: "ju", {'ぢ', 'ょ'}: "jo",
	{'び', 'ゃ'}: "bya", {'び', 'ゅ'}: "byu", {'び', 'ょ'}: "byo",
	{'ぴ', 'ゃ'}: "pya", {'ぴ', 'ゅ'}: "pyu", {'ぴ', 'ょ'}: "pyo",
	{'ふ', 'ぁ'}: "fa", {'ふ', 'ぃ'}: "fi", {'ふ', 'ぇ'}: "fe", {'ふ', 'ぉ'}: "fo",
	{'て', 'ぃ'}: "ti", {'て', 'ゅ'}: "tyu", {'で', 'ぃ'}: "di", {'で', 'ゅ'}: "dyu",
	{'と', 'ぅ'}: "tu", {'ど', 'ぅ'}: "du",
	{'う', 'ぃ'}: "wi", {'う', 'ぇ'}: "we", {'う', 'ぉ'}: "wo",
	{'く', 'ぁ'}: "kwa", {'く', 'ぃ'}: "kwi", {'く', 'ぇ'}: "kwe", {'く', 'ぉ'}: "kwo",
	{'く', 'ゎ'}: "kwa",
	{'ぐ', 'ぁ'}: "gwa", {'ぐ', 'ぃ'}: "gwi", {'ぐ', 'ぇ'}: "gwe", {'ぐ', 'ぉ'}: "gwo",
	{'つ', 'ぁ'}: "tsa", {'つ', 'ぃ'}: "tsi", {'つ', 'ぇ'}: "tse", {'つ', 'ぉ'}: "tso",
	{'す', 'ぃ'}: "si", {'ず', 'ぃ'}: "zi",
	{'ゔ', 'ぁ'}: "va", {'ゔ', 'ぃ'}: "vi", {'ゔ', 'ぇ'}: "ve", {'ゔ', 'ぉ'}: "vo",
	{'ゔ', 'ゅ'}: "vyu",
}

var katakanaSpecials = map[rune]string{
	'ヷ': "va", 'ヸ': "vi", 'ヹ': "ve", 'ヺ': "vo",
}

var longVowels = map[rune]rune{
	'a': 'ā', 'i': 'ī', 'u': 'ū', 'e': 'ē', 'o': 'ō',
	'A': 'Ā', 'I': 'Ī', 'U': 'Ū', 'E': 'Ē', 'O': 'Ō',
}

// romaniseJapanese converts Japanese text to Hepburn romanisation. Kana is
// romanised directly; kanji readings come from KAKASI, which converts text to
// kana first. Non-Japanese runes are left untouched for unidecode to handle.
// Without this, unidecode transliterates kana character-by-character
// ("ジャパニーズ" -> "ziyapanizu") and kanji as Mandarin pinyin
// ("起死開戦" -> "Qi Si Kai Zhan"), which is not useful phonetic romanisation.
func romaniseJapanese(text string) string {
	if containsHan(text) {
		if reading, ok := kakasiReading(text); ok {
			text = reading
		}
	}
	return romaniseKana(text)
}

var (
	kakasiOnce sync.Once
	kakasiConv *kakasi.Kakasi
	kakasiErr  error
)

// kakasiReading returns the kana reading of text, preserving any characters
// KAKASI dropped (such as emoji). It reports false if text contains Han
// characters KAKASI cannot read, so callers fall back to unidecode (which
// handles Chinese text correctly, unlike Japanese readings on unknown kanji).
func kakasiReading(text string) (string, bool) {
	kakasiOnce.Do(func() {
		kakasiConv, kakasiErr = kakasi.NewKakasi()
	})
	if kakasiErr != nil {
		return "", false
	}
	converted, err := kakasiConv.Convert(text)
	if err != nil {
		return "", false
	}
	var b strings.Builder
	rest := text
	prevJapanese := false
	for _, token := range converted {
		idx := strings.Index(rest, token.Orig)
		if idx < 0 {
			continue
		}
		// Keep skipped characters (emoji, unknown kanji) so they still reach
		// unidecode rather than silently disappearing.
		skipped := rest[:idx]
		if containsHan(skipped) {
			return "", false
		}
		if containsHan(token.Orig) && token.Hira == "" {
			return "", false
		}
		b.WriteString(skipped)
		rest = rest[idx+len(token.Orig):]
		japanese := containsHan(token.Orig) || containsKana(token.Orig)
		if skipped == "" && prevJapanese && japanese {
			b.WriteByte(' ')
		}
		if token.Hira != "" {
			if split, ok := splitKanjiReading(token.Orig, token.Hira); ok {
				b.WriteString(split)
			} else {
				b.WriteString(token.Hira)
			}
		} else {
			b.WriteString(token.Orig)
		}
		prevJapanese = japanese
	}
	if containsHan(rest) {
		return "", false
	}
	b.WriteString(rest)
	return b.String(), true
}

// splitKanjiReading splits a whole-name kanji dictionary entry (such as
// 山下達郎, which KAKASI returns as one token) into its two parts when each part
// also has a complete reading. This gives word spacing for romanised names.
func splitKanjiReading(orig, reading string) (string, bool) {
	runes := []rune(orig)
	if len(runes) < 4 || !allHan(runes) {
		return "", false
	}
	mid := len(runes) / 2
	for d := 0; d < len(runes); d++ {
		for _, k := range []int{mid - d, mid + d} {
			if k < 1 || k >= len(runes) {
				continue
			}
			left, ok := kakasiPartReading(string(runes[:k]))
			if !ok {
				continue
			}
			right, ok := kakasiPartReading(string(runes[k:]))
			if !ok || left+right != reading {
				continue
			}
			return left + " " + right, true
		}
	}
	return "", false
}

func kakasiPartReading(part string) (string, bool) {
	converted, err := kakasiConv.Convert(part)
	if err != nil {
		return "", false
	}
	var orig, reading strings.Builder
	for _, token := range converted {
		orig.WriteString(token.Orig)
		if token.Hira != "" {
			reading.WriteString(token.Hira)
		} else {
			reading.WriteString(token.Orig)
		}
	}
	if orig.String() != part {
		return "", false
	}
	return reading.String(), true
}

func allHan(runes []rune) bool {
	for _, r := range runes {
		if !unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return len(runes) > 0
}

func containsKana(text string) bool {
	for _, r := range text {
		if isKana(r) {
			return true
		}
	}
	return false
}

func containsHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// romaniseKana converts Japanese kana to Hepburn romanisation and leaves all
// other runes untouched for unidecode to handle. Without this, unidecode
// transliterates kana character-by-character ("ジャパニーズ" -> "ziyapanizu"),
// which is not useful phonetic romanisation.
func romaniseKana(text string) string {
	rs := []rune(text)
	out := make([]rune, 0, len(rs))
	wordStart := true
	for i := 0; i < len(rs); {
		r := rs[i]
		if r == '・' || r == '･' {
			out = append(out, ' ')
			wordStart = true
			i++
			continue
		}
		if !isKana(r) {
			out = append(out, r)
			switch {
			case unicode.IsSpace(r) || strings.ContainsRune(",.;:!?-([{/&", r):
				wordStart = true
			case unicode.IsLetter(r) || unicode.IsDigit(r):
				wordStart = false
			}
			i++
			continue
		}
		h := hiraganaOf(r)
		switch {
		case h == 'っ':
			// Small tsu geminates the following consonant. The next kana is
			// still processed normally, so write only the leading consonant.
			if i+1 < len(rs) && isKana(rs[i+1]) {
				if nh := hiraganaOf(rs[i+1]); nh != 'っ' && nh != 'ー' {
					if next, _ := kanaToken(rs, i+1); next != "" && !strings.ContainsRune("aeiou", rune(next[0])) {
						lead := rune(next[0])
						if strings.HasPrefix(next, "ch") {
							lead = 't'
						}
						if wordStart {
							lead = unicode.ToUpper(lead)
						}
						out = append(out, lead)
						wordStart = false
					}
				}
			}
			i++
		case h == 'ー':
			if n := len(out); n > 0 {
				if repl, ok := longVowels[out[n-1]]; ok {
					out[n-1] = repl
				}
			}
			i++
		default:
			tok, n := kanaToken(rs, i)
			if wordStart {
				tok = capitalizeASCII(tok)
			}
			out = append(out, []rune(tok)...)
			wordStart = false
			i += n
		}
	}
	return string(out)
}

func capitalizeASCII(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-'a'+'A') + s[1:]
}

func kanaToken(rs []rune, i int) (string, int) {
	if i >= len(rs) {
		return "", 1
	}
	r := rs[i]
	if s, ok := katakanaSpecials[r]; ok {
		return s, 1
	}
	h := hiraganaOf(r)
	if h == 'ん' {
		if i+1 < len(rs) {
			if next := hiraganaOf(rs[i+1]); strings.ContainsRune("あいうえおやゆよ", next) {
				return "n'", 1
			}
		}
		return "n", 1
	}
	if i+1 < len(rs) {
		next := hiraganaOf(rs[i+1])
		if s, ok := kanaCombos[[2]rune{h, next}]; ok {
			return s, 2
		}
	}
	if s, ok := kanaBase[h]; ok {
		return s, 1
	}
	return string(r), 1
}

func isKana(r rune) bool {
	return (r >= 0x3041 && r <= 0x3096) || (r >= 0x30A1 && r <= 0x30FA) || r == 'ー'
}

// hiraganaOf normalises katakana runes to their hiragana equivalents.
func hiraganaOf(r rune) rune {
	if r >= 0x30A1 && r <= 0x30F6 {
		return r - 0x60
	}
	return r
}
