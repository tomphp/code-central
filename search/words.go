// Words: tokenizing text, stemming its words, and parsing a query.

package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Token is one word of a text: its case-folded form and where it sits.
type Token struct {
	Word       string
	Start, End int
}

// Tokenize splits text into its runs of Unicode letters and digits,
// case-folded, with their byte offsets in text.
func Tokenize(text string) []Token {
	var tokens []Token
	start := -1
	for i, r := range text {
		inWord := unicode.IsLetter(r) || unicode.IsDigit(r)
		switch {
		case inWord && start < 0:
			start = i
		case !inWord && start >= 0:
			tokens = append(tokens, Token{strings.ToLower(text[start:i]), start, i})
			start = -1
		}
	}
	if start >= 0 {
		tokens = append(tokens, Token{strings.ToLower(text[start:]), start, len(text)})
	}
	return tokens
}

// Stem strips a case-folded word's light English suffixes (plurals, ed
// and ing) and a final e, so that fails, failed and failing all stem to
// fail. A word with a digit is its own stem.
func Stem(word string) string {
	if strings.ContainsFunc(word, unicode.IsDigit) {
		return word
	}
	stem := stripPlural(word)
	if stripped, ok := stripVerbEnding(stem); ok {
		stem = undouble(stripped)
	}
	if rest, ok := strings.CutSuffix(stem, "e"); ok && isStem(rest) {
		stem = rest
	}
	return stem
}

func stripPlural(word string) string {
	if rest, ok := strings.CutSuffix(word, "ies"); ok && runeCount(rest) >= 2 {
		return rest + "y"
	}
	if rest, ok := strings.CutSuffix(word, "es"); ok && isStem(rest) && hasSibilantEnd(rest) {
		return rest
	}
	if rest, ok := strings.CutSuffix(word, "s"); ok && isStem(rest) && !strings.HasSuffix(rest, "s") &&
		!strings.HasSuffix(rest, "u") && !strings.HasSuffix(rest, "i") {
		return rest
	}
	return word
}

func stripVerbEnding(word string) (string, bool) {
	if rest, ok := strings.CutSuffix(word, "ied"); ok && runeCount(rest) >= 2 {
		return rest + "y", true
	}
	for _, suffix := range []string{"ing", "ed"} {
		if rest, ok := strings.CutSuffix(word, suffix); ok && isStem(rest) {
			return rest, true
		}
	}
	return word, false
}

// undouble drops one of a doubled final consonant left by a verb ending,
// so stopped stems as stop, but not of ll, ss or zz.
func undouble(stem string) string {
	n := len(stem)
	if n < 2 || stem[n-1] != stem[n-2] || strings.ContainsRune("aeiouylsz", rune(stem[n-1])) {
		return stem
	}
	return stem[:n-1]
}

// isStem says whether what is left after stripping a suffix is still a
// word: three letters or more, with a vowel, so string keeps its ing.
func isStem(rest string) bool {
	return runeCount(rest) >= 3 && strings.ContainsAny(rest, "aeiouy")
}

func hasSibilantEnd(word string) bool {
	for _, end := range []string{"s", "x", "z", "ch", "sh"} {
		if strings.HasSuffix(word, end) {
			return true
		}
	}
	return false
}

func runeCount(s string) int { return utf8.RuneCountInString(s) }

func letterCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

// ParsedQuery is a query's words and quoted phrases, and the Exact ID it
// may name.
type ParsedQuery struct {
	// Words are the unquoted words, case-folded, in order.
	Words []QueryWord
	// Phrases are the quoted phrases, each its case-folded words.
	Phrases [][]string
	// ID is set when the whole query has an Exact ID's form.
	ID *IDForm
}

// QueryWord is one unquoted word of a query.
type QueryWord struct {
	Word string
	// Prefix marks the query's last word when no whitespace or phrase
	// follows it: it is still being typed.
	Prefix bool
}

// IDForm is a query shaped like an Exact ID: 1388, #1388 or
// code-central-1388. Prefix is empty for the first two, and case-folded.
type IDForm struct {
	Prefix string
	Number int
}

// IsEmpty says whether the query has nothing to search for.
func (q ParsedQuery) IsEmpty() bool {
	return len(q.Words) == 0 && len(q.Phrases) == 0 && q.ID == nil
}

// ParseQuery reads a query: an unclosed quote runs to the end.
func ParseQuery(text string) ParsedQuery {
	q := ParsedQuery{ID: parseID(strings.TrimSpace(text))}
	parts := strings.Split(text, `"`)
	for i, part := range parts {
		words := Tokenize(part)
		if i%2 == 1 {
			if len(words) > 0 {
				q.Phrases = append(q.Phrases, tokenWords(words))
			}
			continue
		}
		for _, w := range words {
			q.Words = append(q.Words, QueryWord{Word: w.Word})
		}
	}
	if last := len(parts) - 1; last%2 == 0 && endsInWord(parts[last]) {
		q.Words[len(q.Words)-1].Prefix = true
	}
	return q
}

// endsInWord says whether an unquoted part has a word with no whitespace
// after it: the word the query is still typing.
func endsInWord(part string) bool {
	words := Tokenize(part)
	return len(words) > 0 && !strings.ContainsFunc(part[words[len(words)-1].End:], unicode.IsSpace)
}

func tokenWords(tokens []Token) []string {
	words := make([]string, len(tokens))
	for i, t := range tokens {
		words[i] = t.Word
	}
	return words
}

func parseID(text string) *IDForm {
	text = strings.ToLower(strings.TrimPrefix(text, "#"))
	prefix := ""
	if i := strings.LastIndexByte(text, '-'); i >= 0 {
		prefix, text = text[:i], text[i+1:]
		if prefix == "" {
			return nil
		}
	}
	number, ok := parseNumber(text)
	if !ok {
		return nil
	}
	return &IDForm{Prefix: prefix, Number: number}
}

func parseNumber(text string) (int, bool) {
	if text == "" || len(text) > 9 {
		return 0, false
	}
	n := 0
	for _, r := range text {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}
