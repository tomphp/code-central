package copilot_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/factorytest"
	"github.com/tomoram/code-central/factory/harness"
)

const (
	trustWarning = `Warning: Skipped repository hooks (repository settings) and workspace MCP servers (.mcp.json) because the folder "/tmp/scratch/repo" is not trusted.`
	noAuth       = "Error: No authentication information found."
	badToken     = "Error: Authentication token found but could not be validated."
	classicPAT   = "Error: Classic Personal Access Tokens (ghp_) are not supported by Copilot."
	noModels     = "Error: Failed to load models"
	unreachable  = "Copilot could not connect to the Copilot API to retrieve the list of available models."
	badEffort    = `Error: Reasoning effort "none" is not supported for model "claude-sonnet-5.5".`
	unknownModel = `Execution failed: Model "no-such-model" is not available.`
)

func failedRun(steps ...factorytest.Step) []factorytest.Step {
	return append(steps, factorytest.CopilotResult(1), factorytest.Exit(1))
}

func TestACopilotTurnsEndIsSortedIntoItsOutcomeKind(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		steps []factorytest.Step
		kind  harness.Kind
		class string
	}{
		"done":                    {[]factorytest.Step{factorytest.CopilotResult(0)}, harness.Done, ""},
		"done with a warning":     {[]factorytest.Step{factorytest.CopilotStderr(trustWarning), factorytest.CopilotResult(0)}, harness.Done, ""},
		"done despite an error":   {[]factorytest.Step{factorytest.CopilotStderr(noModels), factorytest.CopilotResult(0)}, harness.Done, ""},
		"failed":                  {failedRun(factorytest.CopilotSay("I can't.")), harness.Failed, ""},
		"failed with a warning":   {failedRun(factorytest.CopilotStderr(trustWarning)), harness.Failed, ""},
		"missing login":           {failedRun(factorytest.CopilotStderr(noAuth)), harness.LoginFailed, "authentication_failed"},
		"a token it can't use":    {failedRun(factorytest.CopilotStderr(badToken)), harness.LoginFailed, "authentication_failed"},
		"a classic token":         {[]factorytest.Step{factorytest.CopilotStderr(classicPAT), factorytest.Exit(1)}, harness.LoginFailed, "authentication_failed"},
		"an unreachable API":      {failedRun(factorytest.CopilotStderr(noModels), factorytest.CopilotStderr(unreachable)), harness.Outage, "connection_error"},
		"a model it doesn't have": {failedRun(factorytest.CopilotSessionError("query", unknownModel)), harness.ModelRejected, "model_not_found"},
		"an effort it won't run":  {failedRun(factorytest.CopilotStderr(badEffort)), harness.EffortRejected, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})

			o := tt.run("turn-1", tc.steps...)

			wantKind(t, o, tc.kind)
			if o.ErrorClass != tc.class {
				t.Errorf("the error class is %q, want %q", o.ErrorClass, tc.class)
			}
		})
	}
}

func TestARejectedModelsOutcomeQuotesCopilotsError(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	o := tt.run("turn-1", failedRun(factorytest.CopilotSessionError("query", unknownModel))...)

	if o.LastText != unknownModel {
		t.Errorf("the last text is %q, want copilot's error %q", o.LastText, unknownModel)
	}
}

func TestARejectedEffortsOutcomeNamesTheLevelsCopilotListsOrNoneWhenItListsNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		stderr []string
		want   []string
	}{
		"a level for this model": {[]string{badEffort}, nil},
		"an unknown level": {[]string{
			"error: invalid value 'bogus' for '--reasoning-effort <level>'",
			"  [possible values: none, minimal, low, medium, high, xhigh, max]",
		}, []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})
			var steps []factorytest.Step
			for _, l := range tc.stderr {
				steps = append(steps, factorytest.CopilotStderr(l))
			}

			o := tt.run("turn-1", failedRun(steps...)...)

			wantKind(t, o, harness.EffortRejected)
			if !slices.Equal(o.Efforts, tc.want) {
				t.Errorf("the Efforts are %q, want %q", o.Efforts, tc.want)
			}
			if !strings.Contains(o.LastText, "reasoning-effort") && !strings.Contains(o.LastText, "Reasoning effort") {
				t.Errorf("the last text is %q, want copilot's error", o.LastText)
			}
		})
	}
}

func TestAStoppedTurnIsStoppedWhateverItPrintedLast(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	tt.h.Script("turn-1", factorytest.CopilotStderr(noAuth), factorytest.Wait(), factorytest.CopilotResult(1))
	stop, cancel := context.WithCancel(context.Background())
	ran := make(chan harness.Outcome)
	go func() { ran <- tt.harness.Run(stop, tt.turn("turn-1")) }()
	tt.h.WaitFor("copilot to start", func() bool { return len(tt.h.Calls()) == 1 })

	cancel()

	wantKind(t, <-ran, harness.Stopped)
}

const sonnet = "claude-sonnet-5.5"

func TestEachAgentAndModelsTokensArePostedOnceAsUsage(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	tt.run("turn-1",
		factorytest.CopilotUsageFile(map[string]map[string]factorytest.CopilotTokens{
			"main":        {sonnet: {Input: 6, CacheRead: 47298, CacheWrite: 8943, Output: 272}},
			"code-review": {sonnet: {Input: 10, CacheRead: 1, CacheWrite: 2, Output: 348}, "gpt-5": {Input: 5, Output: 7}},
			"explore":     {sonnet: {Input: 1, Output: 2}},
		}),
		factorytest.CopilotResult(0),
	)

	type posted struct {
		Agent, AgentType, Kind, Model string
		Tokens                        api.Tokens
	}
	var got []posted
	for _, r := range tt.usage {
		if r.Time.IsZero() {
			t.Errorf("Usage %+v has no time", r)
		}
		got = append(got, posted{r.Agent, r.AgentType, r.Kind, r.Model, r.Tokens})
	}
	slices.SortFunc(got, func(a, b posted) int { return strings.Compare(a.Agent+a.Model, b.Agent+b.Model) })
	want := []posted{
		{"", "", "implementation", sonnet, api.Tokens{InputTokens: 6, CacheReadTokens: 47298, CacheWriteTokens: 8943, OutputTokens: 272}},
		{"code-review", "code-review", "review", sonnet, api.Tokens{InputTokens: 10, CacheReadTokens: 1, CacheWriteTokens: 2, OutputTokens: 348}},
		{"code-review", "code-review", "review", "gpt-5", api.Tokens{InputTokens: 5, OutputTokens: 7}},
		{"explore", "explore", "subagent", sonnet, api.Tokens{InputTokens: 1, OutputTokens: 2}},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Usage posted\n got %+v\nwant %+v", got, want)
	}
}

func TestATurnThatReportsNoTokensPostsNoUsageNotZeros(t *testing.T) {
	t.Parallel()
	for name, steps := range map[string][]factorytest.Step{
		"no file":               {factorytest.CopilotResult(0)},
		"a file of nothing":     {factorytest.CopilotUsageJSON(map[string]any{}), factorytest.CopilotResult(0)},
		"a model with no usage": {factorytest.CopilotUsageJSON(map[string]any{"agentMetrics": map[string]any{"main": map[string]any{"modelMetrics": map[string]any{sonnet: map[string]any{}}}}}), factorytest.CopilotResult(0)},
		"a file cut short":      {{UsageFile: `{"agentMetrics":`}, factorytest.CopilotResult(0)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})

			wantKind(t, tt.run("turn-1", steps...), harness.Done)

			if len(tt.usage) != 0 {
				t.Errorf("Usage posted %+v, want none", tt.usage)
			}
		})
	}
}

func TestAFailedTurnsTokensAreStillPosted(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	o := tt.run("turn-1", failedRun(factorytest.CopilotUsageFile(map[string]map[string]factorytest.CopilotTokens{"main": {sonnet: {Input: 3, Output: 4}}}))...)

	wantKind(t, o, harness.Failed)
	if len(tt.usage) != 1 || tt.usage[0].OutputTokens != 4 {
		t.Errorf("Usage posted %+v, want the failed Turn's one response", tt.usage)
	}
}

func TestATurnDoesntPostTheTokensAnEarlierTurnLeftInItsSessionsFolder(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	tokens := factorytest.CopilotUsageFile(map[string]map[string]factorytest.CopilotTokens{"main": {sonnet: {Input: 3, Output: 4}}})
	tt.run("turn-1", tokens, factorytest.CopilotResult(0))
	tt.usage = nil

	tt.h.Script("turn-1", factorytest.CopilotResult(0))
	tt.harness.Run(context.Background(), tt.turn("turn-1"))

	if len(tt.usage) != 0 {
		t.Errorf("Usage posted %+v by a Turn that reported none", tt.usage)
	}
}
