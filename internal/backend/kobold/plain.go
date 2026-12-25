package kobold

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// koboldcpp's CLIP tokenizer (SD 1.5, SDXS and others) fails on characters
// that take two or four bytes in UTF-8: é, °, Cyrillic, emoji. It returns an
// empty picture without saying why. Three bytes, such as — or 中, are fine.
func troubles(r rune) bool { return r >= 0x80 && r < 0x800 || r >= 0x10000 }

var spelled = map[rune]string{
	'ß': "ss", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE", 'ø': "o", 'Ø': "O", 'ł': "l", 'Ł': "L",
	'đ': "d", 'Đ': "D", 'ð': "d", 'Ð': "D", 'þ': "th", 'Þ': "Th", 'ı': "i",
	'½': " 1/2", '¼': " 1/4", '¾': " 3/4",
	'°': " degrees ", '×': "x", '÷': "/", '±': "+-", 'µ': "micro", '«': `"`, '»': `"`,
	'\u00ad': "", // soft hyphen
}

var loraTag = regexp.MustCompile(`<lora:[^>]*>`)

// plain rewrites text without the characters that cause trouble. Letters it
// cannot spell differently are left out and returned as lost.
func plain(text string) (out, lost string) {
	var b, l strings.Builder
	rewrite := func(s string) {
		for _, r := range s {
			if !troubles(r) {
				b.WriteRune(r)
				continue
			}
			if s, ok := spelled[r]; ok {
				b.WriteString(s)
				continue
			}
			for _, d := range norm.NFKD.String(string(r)) { // é = e and an accent
				switch {
				case !troubles(d):
					b.WriteRune(d)
				case unicode.IsLetter(d):
					l.WriteRune(r)
				case !unicode.IsMark(d): // emoji and symbols
					b.WriteByte(' ')
				}
			}
		}
	}
	at := 0
	for _, m := range loraTag.FindAllStringIndex(text, -1) { // file names must stay as they are
		rewrite(text[at:m[0]])
		b.WriteString(text[m[0]:m[1]])
		at = m[1]
	}
	rewrite(text[at:])
	if b.String() == text {
		return text, ""
	}
	return strings.Join(strings.Fields(b.String()), " "), l.String()
}
