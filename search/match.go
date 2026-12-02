// Matching a record's words: phrases in order, the stems it uses, and
// words one edit apart.

package search

import "slices"

// hasPhrases says whether every phrase appears, in order and next to
// each other, within one of r's texts.
func (r *record) hasPhrases(phrases [][]string) bool {
	for _, phrase := range phrases {
		if !slices.ContainsFunc(r.fields, func(f indexedField) bool { return f.hasPhrase(phrase) }) {
			return false
		}
	}
	return true
}

func (f indexedField) hasPhrase(phrase []string) bool {
	for start := 0; start+len(phrase) <= len(f.tokens); start++ {
		if slices.EqualFunc(f.tokens[start:start+len(phrase)], phrase, func(t Token, w string) bool { return t.Word == w }) {
			return true
		}
	}
	return false
}

// uses says whether any of r's fields has stem.
func (r *record) uses(stem string) bool {
	for _, counts := range r.counts {
		if counts[stem] > 0 {
			return true
		}
	}
	return false
}

// titleStems are the stems of r's title, all marked when the query is
// the title.
func (r *record) titleStems() map[string]bool {
	stems := map[string]bool{}
	for _, f := range r.fields {
		if f.name == FieldTitle {
			for _, stem := range f.stems {
				stems[stem] = true
			}
		}
	}
	return stems
}

// oneEditApart says whether a and b differ by exactly one insertion,
// deletion, substitution or swap of adjacent letters.
func oneEditApart(a, b string) bool {
	if a == b || len(a)-len(b) > 4 || len(b)-len(a) > 4 {
		return false
	}
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) < len(y) {
		return slices.Equal(x[i:], y[i+1:])
	}
	if slices.Equal(x[i+1:], y[i+1:]) {
		return true
	}
	return i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && slices.Equal(x[i+2:], y[i+2:])
}
