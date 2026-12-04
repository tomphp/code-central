package core

import (
	"strings"
	"unicode"
)

// maxTitle is the most characters a Title line has.
const maxTitle = 80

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
	cut := maxTitle - 1
	if i := lastSpace(r[:cut+1]); i > 0 {
		if head := strings.TrimRightFunc(string(r[:i]), endsClause); head != "" {
			return head + "…"
		}
	}
	return string(r[:cut]) + "…"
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
			s = string(r[:i])
		}
		return s, strings.TrimSpace(s) != ""
	}
	return "", false
}

func lastSpace(r []rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if unicode.IsSpace(r[i]) {
			return i
		}
	}
	return -1
}

func endsClause(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",;:", r)
}
