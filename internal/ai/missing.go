package ai

import (
	"regexp"
	"strings"

	"github.com/yjlion/genwell/internal/models"
)

var (
	quotedRe = regexp.MustCompile(`"([^"]+)"|“([^”]+)”`)
	// Letters and digits apart, so that "2girls" and "yellow_hat" match too.
	tokenRe = regexp.MustCompile(`\p{L}+|\p{N}+|[.,;:!?()\n]`)
)

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// Words that say nothing about what should be seen, or are easily reworded.
var filler = set(`a an the and or but of in on at to by for from with into onto over under near as is are be being been was were has have having
it its his her hers him he she they them their this that these those there who which while where when very some any one
i me my we our you your want wants would like please make create draw generate show showing shows give
picture pictures image images photo photos photograph style looking wearing wears dressed holding holds sitting standing next beside nearby around front behind ground background foreground`)

var numbers = map[string]string{"two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10"}

// Forms that cutting off the ending does not make equal.
var irregular = map[string]string{"grey": "gray", "asleep": "sleep", "men": "man", "women": "woman", "feet": "foot", "teeth": "tooth", "mice": "mouse", "geese": "goose"}

// Tag models say "1girl" and "1boy" for people of any age.
var people = set(`woman women lady ladies girl girls man men guy guys boy boys person people`)

// stem makes "smiling" and "smiles", or "grey" and "gray", the same word.
func stem(w string) string {
	if n, ok := numbers[w]; ok {
		return n
	}
	if base, ok := irregular[w]; ok {
		w = base
	}
	if len(w) > 4 {
		w = strings.Replace(w, "our", "or", 1) // colour, armour
	}
	for _, end := range []string{"ing", "ies", "ed", "es", "s", "y", "e"} {
		if s, ok := strings.CutSuffix(w, end); ok && len(s) >= 3 {
			if n := len(s); n > 3 && s[n-1] == s[n-2] { // running
				s = s[:n-1]
			}
			if v, ok := strings.CutSuffix(s, "v"); ok { // scarves and scarf
				s = v + "f"
			}
			return s
		}
	}
	return w
}

// missing lists what an idea names that its rewritten prompt does not mention.
// It compares words, so a synonym can count as missing. If most words differ,
// the idea was translated or put quite differently: then only quoted text is
// reported, and comparable is false.
func missing(idea, prompt string, p models.Profile) (lost []string, comparable bool) {
	lower := strings.ToLower(prompt)
	for _, m := range quotedRe.FindAllStringSubmatch(idea, -1) {
		if text := m[1] + m[2]; !strings.Contains(lower, strings.ToLower(strings.TrimSpace(text))) {
			lost = append(lost, `"`+text+`"`)
		}
	}

	var said []string
	for _, w := range tokenRe.FindAllString(lower, -1) {
		said = append(said, stem(w))
	}
	mentions := func(s string) bool {
		for _, w := range said {
			// "fisher" is close enough to "fisherman", but "car" is not to "carpet".
			if w == s || len(s) >= 4 && strings.HasPrefix(w, s) || len(w) >= 4 && strings.HasPrefix(s, w) {
				return true
			}
		}
		return false
	}

	var phrases []string
	total, gone := 0, 0
	joined, unwanted := false, false
	for _, w := range tokenRe.FindAllString(strings.ToLower(quotedRe.ReplaceAllString(idea, ",")), -1) {
		switch {
		case strings.ContainsAny(w, ".,;:!?()\n"), w == "but":
			joined, unwanted = false, false
			continue
		case w == "no", w == "not", w == "without", w == "avoid", w == "never":
			unwanted = true // belongs in the negative prompt, if anywhere
		}
		if unwanted || filler[w] || len(w) == 1 && w[0] > '9' || p.Style == models.Booru && people[w] {
			joined = false
			continue
		}
		total++
		if mentions(stem(w)) {
			joined = false
			continue
		}
		gone++
		if joined {
			phrases[len(phrases)-1] += " " + w
		} else {
			phrases = append(phrases, w)
		}
		joined = true
	}
	if gone*2 > total {
		return lost, false
	}
	return append(lost, phrases...), true
}
