// A Hit's snippet: whole words around its matches, the matched words
// marked.

package search

import (
	"strings"
	"unicode"
)

const (
	// snippetLength is about how many characters a snippet runs to, and
	// snippetLead how many of them may come before the first match.
	snippetLength = 160
	snippetLead   = 50
)

// titleSnippet is the title, with the words whose stems are marked.
func (r *record) titleSnippet(marked map[string]bool) []Segment {
	for _, f := range r.fields {
		if f.name == FieldTitle {
			return f.segments(marked, 0, len(f.text))
		}
	}
	return []Segment{{Text: r.title}}
}

// snippet is about snippetLength characters of whole words around the
// first marked word of the text in field with the most marked words.
func (r *record) snippet(field string, marked map[string]bool) []Segment {
	if field == FieldTitle {
		return r.titleSnippet(marked)
	}
	best, most := indexedField{}, -1
	for _, f := range r.fields {
		if n := f.markedCount(marked); f.name == field && n > most {
			best, most = f, n
		}
	}
	from, to := best.window(marked)
	return best.segments(marked, from, to)
}

func (f indexedField) markedCount(marked map[string]bool) int {
	n := 0
	for _, stem := range f.stems {
		if marked[stem] {
			n++
		}
	}
	return n
}

// window finds the byte range of whole words to show: from a little
// before the first marked word, as far as snippetLength allows.
func (f indexedField) window(marked map[string]bool) (int, int) {
	tokens := f.tokens
	if len(tokens) == 0 {
		return 0, len(f.text)
	}
	first := 0
	for i, stem := range f.stems {
		if marked[stem] {
			first = i
			break
		}
	}
	start, end := first, first
	for start > 0 && tokens[first].End-tokens[start-1].Start <= snippetLead {
		start--
	}
	for end+1 < len(tokens) && tokens[end+1].End-tokens[start].Start <= snippetLength {
		end++
	}
	for start > 0 && tokens[end].End-tokens[start-1].Start <= snippetLength {
		start--
	}
	from, to := tokens[start].Start, tokens[end].End
	if start == 0 {
		from = 0
	}
	if end == len(tokens)-1 {
		to = len(f.text)
	}
	return from, to
}

// segments splits text[from:to] into plain runs and marked words, its
// whitespace squashed to single spaces.
func (f indexedField) segments(marked map[string]bool, from, to int) []Segment {
	shown := f.text[from:to]
	if strings.TrimSpace(shown) == "" {
		return nil
	}
	from += len(shown) - len(strings.TrimLeftFunc(shown, unicode.IsSpace))
	to -= len(shown) - len(strings.TrimRightFunc(shown, unicode.IsSpace))
	var segments []Segment
	plain := func(text string) {
		if text = squash(text); text != "" {
			segments = append(segments, Segment{Text: text})
		}
	}
	at := from
	for i, t := range f.tokens {
		if t.Start < from || t.End > to || !marked[f.stems[i]] {
			continue
		}
		plain(f.text[at:t.Start])
		segments = append(segments, Segment{Text: f.text[t.Start:t.End], Match: true})
		at = t.End
	}
	plain(f.text[at:to])
	return segments
}

// squash turns each run of whitespace in text into one space.
func squash(text string) string {
	var out strings.Builder
	space := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteRune(r)
	}
	if space {
		out.WriteByte(' ')
	}
	return out.String()
}
