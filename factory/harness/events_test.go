package harness_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tomoram/code-central/factory/harness"
)

func TestAToolCallIsOneLineOfItsToolAndSummary(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 130)
	for name, tc := range map[string]struct{ summary, want string }{
		"summary":            {"go test ./...", "bash: go test ./..."},
		"whitespace":         {"  go test\n\t./...  ", "bash: go test ./..."},
		"no summary":         {"", "bash"},
		"a blank summary":    {" \n ", "bash"},
		"a long summary cut": {long, "bash: " + strings.Repeat("é", 119) + "…"},
		"just short enough":  {long[:240], "bash: " + long[:240]},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := harness.ToolCall("bash", tc.summary); got != tc.want {
				t.Errorf("ToolCall(bash, %q) = %q, want %q", tc.summary, got, tc.want)
			}
		})
	}
}

func TestAToolResultIsCutTo4KBOfWholeRunes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text, want string
		cut        bool
	}{
		"short":             {"ok", "ok", false},
		"exactly 4KB":       {strings.Repeat("a", 4096), strings.Repeat("a", 4096), false},
		"over 4KB":          {strings.Repeat("a", 4097), strings.Repeat("a", 4096), true},
		"a rune on the cut": {strings.Repeat("a", 4095) + "é", strings.Repeat("a", 4095), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, cut := harness.CutToolResult(tc.text)
			if got != tc.want || cut != tc.cut {
				t.Errorf("CutToolResult cut to %d bytes (cut %v), want %d (cut %v)", len(got), cut, len(tc.want), tc.cut)
			}
		})
	}
}

func TestFirstStringIsAnObjectsFirstNonBlankStringValue(t *testing.T) {
	t.Parallel()
	for object, want := range map[string]string{
		`{"command":"ls","description":"List"}`: "ls",
		`{"count":2,"path":"shed/paint.go"}`:    "shed/paint.go",
		`{"command":"  ","description":"List"}`: "List",
		`{"nested":{"path":"x"},"flag":true}`:   "",
		`{}`:                                    "",
		`["ls"]`:                                "",
		`"ls"`:                                  "",
		`{"command":`:                           "",
		``:                                      "",
	} {
		if got := harness.FirstString(json.RawMessage(object)); got != want {
			t.Errorf("FirstString(%s) = %q, want %q", object, got, want)
		}
	}
}
