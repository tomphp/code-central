// What every Harness does alike in making Session Events (ADR 0008) of
// its tool calls and their results.

package harness

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// toolResultMax is the most bytes of a tool result's text posted.
const toolResultMax = 4 << 10

// CutToolResult cuts a tool result's text to the most bytes of whole
// runes posted, and says whether it cut it.
func CutToolResult(text string) (string, bool) {
	if len(text) <= toolResultMax {
		return text, false
	}
	n := toolResultMax
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n], true
}

// summaryMax is the most characters a tool call's summary runs to.
const summaryMax = 120

// ToolCall is a tool call as one line, "<tool>: <summary>", or "<tool>"
// when summary is empty. The summary's whitespace is collapsed, and a
// long one is cut, ending in an ellipsis.
func ToolCall(tool, summary string) string {
	s := strings.Join(strings.Fields(summary), " ")
	if r := []rune(s); len(r) > summaryMax {
		s = string(r[:summaryMax-1]) + "…"
	}
	if s == "" {
		return tool
	}
	return tool + ": " + s
}

// FirstString is the first non-empty string value of a JSON object, in
// the order it is written.
func FirstString(object json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(object))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return ""
	}
	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return ""
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			return ""
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
