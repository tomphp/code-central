package core

import (
	"strings"
	"unicode"
)

// The Title line (Spec code-central-1480): a title made from free text is
// its first line, clipped to its first sentence or at a word when long.

// maxTitle is the most characters a Title line has.
const maxTitle = 80

// clipWidth is the most characters a clipped line keeps before its "…".
const clipWidth = maxTitle - 1

// titleLine is the text's Title line: its first non-blank line, without
// any Markdown heading marks, clipped; empty when the text is blank.
func titleLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if line != "" {
			return clipTitle(line)
		}
	}
	return ""
}

// clipTitle is line as it is if it has at most maxTitle characters; else
// its first sentence, if that fits, without a closing full stop; else line
// cut at the last whitespace that leaves room for "…", or hard at that
// width when there is none.
func clipTitle(line string) string {
	r := []rune(line)
	if len(r) <= maxTitle {
		return line
	}
	if s, ok := firstSentence(r); ok {
		return s
	}
	if i := lastSpaceAtMost(r, clipWidth); i > 0 {
		if head := strings.TrimRightFunc(string(r[:i]), isSpaceOrClausePunct); head != "" {
			return head + "…"
		}
	}
	return string(r[:clipWidth]) + "…"
}

// firstSentence is r up to its first '.', '?' or '!' followed by
// whitespace, without a closing full stop, if that sentence is non-empty
// and has at most maxTitle characters.
func firstSentence(r []rune) (string, bool) {
	for i := 0; i+1 < len(r) && i < maxTitle; i++ {
		if !strings.ContainsRune(".?!", r[i]) || !unicode.IsSpace(r[i+1]) {
			continue
		}
		s := string(r[:i+1])
		if r[i] == '.' {
			s = strings.TrimSpace(string(r[:i]))
		}
		return s, s != ""
	}
	return "", false
}

// lastSpaceAtMost is the index of r's last whitespace at or before i, so
// that cutting there keeps at most i characters; -1 when there is none.
func lastSpaceAtMost(r []rune, i int) int {
	for ; i >= 0; i-- {
		if unicode.IsSpace(r[i]) {
			return i
		}
	}
	return -1
}

// isSpaceOrClausePunct is whether r is trimmed from the end of a clipped
// line: whitespace, or a ',', ';' or ':' left dangling by the cut.
func isSpaceOrClausePunct(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",;:", r)
}
