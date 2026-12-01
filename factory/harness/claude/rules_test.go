package claude_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/claude"
)

func TestADeniedCallBecomesThePermissionRuleThatAllowsIt(t *testing.T) {
	t.Parallel()
	rules := claude.New(claude.Options{}).Denials()
	wt := filepath.Join(t.TempDir(), "acme-7")
	for _, c := range []struct{ tool, input, want string }{
		{"Bash", `{"command":"npm install"}`, "shell(npm install)"},
		{"Bash", `{}`, "shell"},
		{"Bash", `{"command":"echo \"(\""}`, "shell(echo:*)"},
		{"Bash", `{"command":"echo a:*"}`, "shell(echo:*)"},
		{"Bash", `{"command":"(cd x && make"}`, "shell"},
		{"Edit", pathInput("file_path", wt, "src/b.go"), "write(src/b.go)"},
		{"Write", pathInput("file_path", wt, "c.go"), "write(c.go)"},
		{"NotebookEdit", pathInput("notebook_path", wt, "n.ipynb"), "write(n.ipynb)"},
		{"Edit", `{"file_path":"src/rel.go"}`, "write(src/rel.go)"},
		{"Edit", pathInput("file_path", filepath.Dir(wt), "elsewhere/x.go"), "write"},
		{"Write", pathInput("file_path", wt+"0", "x.go"), "write"},
		{"Edit", `{}`, "write"},
		{"Read", pathInput("file_path", wt, "go.mod"), "read(go.mod)"},
		{"Read", pathInput("file_path", filepath.Dir(wt), ".netrc"), "read"},
		{"WebFetch", `{"url":"https://example.com/x?y=1"}`, "url(example.com)"},
		{"WebFetch", `{"url":"not a url"}`, "url"},
		{"mcp__github__create_issue", `{"title":"x"}`, "mcp(github/create_issue)"},
		{"mcp__github", `{}`, "mcp(github)"},
	} {
		got, ok := rules.Rule(harness.Denial{Tool: c.tool, Input: json.RawMessage(c.input)}, wt)
		if !ok || got.String() != c.want {
			t.Errorf("%s %s: rule %q (%v), want %q", c.tool, c.input, got, ok, c.want)
		}
	}
}

// pathInput is a tool input whose field is the path rel under dir.
func pathInput(field, dir, rel string) string {
	b, _ := json.Marshal(map[string]string{field: filepath.Join(dir, filepath.FromSlash(rel))})
	return string(b)
}

func TestADeniedCallNoPermissionRuleKindCoversHasNoRule(t *testing.T) {
	t.Parallel()
	rules := claude.New(claude.Options{}).Denials()
	for _, tool := range []string{"Task", "WebSearch", "Glob"} {
		if got, ok := rules.Rule(harness.Denial{Tool: tool, Input: json.RawMessage(`{}`)}, "/work/acme-7"); ok {
			t.Errorf("%s: rule %q, want none", tool, got)
		}
	}
}

func TestAStageSkillRunsAsASlashCommandWithTheTicketAsItsArguments(t *testing.T) {
	t.Parallel()
	if got := claude.New(claude.Options{}).SkillPrompt("implement", "acme-7"); got != "/implement acme-7" {
		t.Errorf("prompt %q", got)
	}
}

func TestClaudeTellsTheAgentToLoadTheDeferredToolsWithToolSearch(t *testing.T) {
	t.Parallel()
	want := "The code-central tools are deferred: load their schemas with ToolSearch (`select:mcp__code-central__get_ticket,...`) before you call them"
	if got := claude.New(claude.Options{}).ToolLoadingNote(); got != want {
		t.Errorf("note %q", got)
	}
}
