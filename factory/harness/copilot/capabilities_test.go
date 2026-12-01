package copilot_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/tomoram/code-central/factory/factorytest"
	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/copilot"
)

func TestCopilotDetectsReviewsAndDenialsButReportsNoPlanLimits(t *testing.T) {
	t.Parallel()
	h := copilot.New(copilot.Options{})
	if c := h.Capabilities(); c != (harness.Capabilities{ReviewDetection: true}) {
		t.Errorf("Capabilities %+v, want review detection only", c)
	}
	if h.Denials() == nil {
		t.Fatal("Denials is nil")
	}
}

func TestADeniedCallBecomesThePermissionRuleThatAllowsIt(t *testing.T) {
	t.Parallel()
	rules := copilot.New(copilot.Options{}).Denials()
	for _, c := range []struct {
		d    harness.Denial
		want string
	}{
		{harness.Denial{Tool: "bash", Input: json.RawMessage(`{"command":"touch denied.txt","description":"x"}`)}, "shell(touch:*)"},
		{harness.Denial{Tool: "bash", Input: json.RawMessage(`{"command":"  npm\tinstall"}`)}, "shell(npm:*)"},
		{harness.Denial{Tool: "bash", Input: json.RawMessage(`{}`)}, "shell"},
		{harness.Denial{Tool: "github-mcp-create_issue", Input: json.RawMessage(`{}`), MCPServer: "github-mcp"}, "mcp(github-mcp)"},
		{harness.Denial{Tool: "edit", Input: json.RawMessage(`{"path":"/work/acme-7/b.go"}`)}, "write"},
		{harness.Denial{Tool: "create", Input: json.RawMessage(`{"path":"/a/c.go"}`)}, "write"},
		{harness.Denial{Tool: "view", Input: json.RawMessage(`{"path":"/work/acme-7/go.mod"}`)}, "read"},
		{harness.Denial{Tool: "web_fetch", Input: json.RawMessage(`{"url":"https://example.com"}`)}, "url"},
	} {
		got, ok := rules.Rule(c.d, "/work/acme-7")
		if !ok || got.String() != c.want {
			t.Errorf("%s %s: rule %q (%v), want %q", c.d.Tool, c.d.Input, got, ok, c.want)
		}
	}
}

func TestADeniedCopilotCallNoPermissionRuleKindCoversHasNoRule(t *testing.T) {
	t.Parallel()
	rules := copilot.New(copilot.Options{}).Denials()
	for _, tool := range []string{"task", "glob"} {
		if got, ok := rules.Rule(harness.Denial{Tool: tool, Input: json.RawMessage(`{}`)}, "/work/acme-7"); ok {
			t.Errorf("%s: rule %q, want none", tool, got)
		}
	}
}

func TestATurnsDeniedCallsAreItsDenialsAndOtherFailuresAreNot(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	o := tt.run("turn-1",
		factorytest.CopilotToolCall("c1", "bash", `{"command":"npm install"}`),
		factorytest.CopilotDenied("c1"),
		factorytest.CopilotMCPToolCall("c2", "github", "create_issue", `{"title":"x"}`),
		factorytest.CopilotDenied("c2"),
		factorytest.CopilotToolCall("c3", "bash", `{"command":"false"}`),
		factorytest.CopilotToolResult("c3", "exit 1", false),
		factorytest.CopilotSay("I couldn't install."),
		factorytest.CopilotResult(0),
	)

	wantKind(t, o, harness.Done)
	type denial struct{ Tool, Input, MCPServer string }
	var got []denial
	for _, d := range o.Denials {
		got = append(got, denial{d.Tool, string(d.Input), d.MCPServer})
	}
	want := []denial{
		{"bash", `{"command":"npm install"}`, ""},
		{"github-create_issue", `{"title":"x"}`, "github"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("denials\n got %+v\nwant %+v", got, want)
	}
}

func TestATurnCalledTheReviewWhenItRanTheCodeReviewAgentOrSkill(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tool, arguments string
		want            bool
	}{
		"the code-review agent":        {"task", `{"name":"review","agent_type":"code-review","prompt":"Review it","mode":"sync"}`, true},
		"the code-review skill":        {"skill", `{"skill":"code-review"}`, true},
		"a plugin's code-review skill": {"skill", `{"skill":"mattpocock-skills:code-review"}`, true},
		"another agent":                {"task", `{"name":"look","agent_type":"explore","prompt":"Look"}`, false},
		"another skill":                {"skill", `{"skill":"greet"}`, false},
		"a command naming code-review": {"bash", `{"command":"echo code-review"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})

			o := tt.run("turn-1",
				factorytest.CopilotToolCall("c1", c.tool, c.arguments),
				factorytest.CopilotToolResult("c1", "done", true),
				factorytest.CopilotResult(0))

			if o.ReviewCalled != c.want {
				t.Errorf("ReviewCalled %t, want %t", o.ReviewCalled, c.want)
			}
		})
	}
}

func TestADeniedOrUnfinishedReviewCallIsNoReview(t *testing.T) {
	t.Parallel()
	review := factorytest.CopilotToolCall("c1", "skill", `{"skill":"code-review"}`)
	for name, steps := range map[string][]factorytest.Step{
		"denied":     {review, factorytest.CopilotDenied("c1"), factorytest.CopilotResult(0)},
		"unfinished": {review, factorytest.CopilotResult(0)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})

			if o := tt.run("turn-1", steps...); o.ReviewCalled {
				t.Error("ReviewCalled, want a review only once its call ran")
			}
		})
	}
}
