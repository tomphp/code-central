package copilot_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/factorytest"
	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/copilot"
)

func TestMain(m *testing.M) { factorytest.Main(m) }

const mcpConfig = `{"mcpServers":{"code-central":{"type":"http","url":"http://localhost:1/p/acme/mcp"}}}`

// turnTest is the Copilot CLI Harness over the rig's fake copilot, and
// the Session Events a Turn got.
type turnTest struct {
	h       *factorytest.Rig
	harness *copilot.Harness
	root    string
	lines   factorytest.Lines

	mu     sync.Mutex
	events []api.SessionEvent
	usage  []api.UsageResponse
}

// options are the Factory's flags a test's Harness is built with.
type options struct {
	bypass bool
	args   []string
}

func newTurnTest(t *testing.T, o options) *turnTest {
	t.Helper()
	h := factorytest.New(t, factorytest.FakeGit())
	root := t.TempDir()
	return &turnTest{h: h, root: root, harness: copilot.New(copilot.Options{
		Path: h.Copilot(), Environ: h.Environ(), Clock: h.Clock,
		Bypass: o.bypass, Args: o.args, MCPConfig: mcpConfig, InstructionsRoot: root,
	})}
}

// turn is a Turn of id, whose script the fake runs, in the rig's repo,
// its Session Events recorded.
func (tt *turnTest) turn(id string) harness.Turn {
	t := tt.h.Turn(id, &tt.lines)
	t.OnEvent = func(e api.SessionEvent) {
		tt.mu.Lock()
		defer tt.mu.Unlock()
		tt.events = append(tt.events, e)
	}
	t.UsageKind = "implementation"
	t.OnUsage = func(r api.UsageResponse) {
		tt.mu.Lock()
		defer tt.mu.Unlock()
		tt.usage = append(tt.usage, r)
	}
	return t
}

// run scripts id with steps and runs its Turn to its end.
func (tt *turnTest) run(id string, steps ...factorytest.Step) harness.Outcome {
	tt.h.Script(id, steps...)
	return tt.harness.Run(context.Background(), tt.turn(id))
}

func (tt *turnTest) call(t *testing.T) factorytest.Call {
	t.Helper()
	calls := tt.h.Calls()
	if len(calls) != 1 {
		t.Fatalf("copilot ran %d times, want once", len(calls))
	}
	return calls[0]
}

func wantKind(t *testing.T, o harness.Outcome, want harness.Kind) {
	t.Helper()
	if o.Kind != want {
		t.Fatalf("the Turn ended %q (%s), want %q", o.Kind, o.ExitDetail, want)
	}
}

func TestATurnWhoseResultIsExitZeroIsDoneWithItsLastText(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	o := tt.run("turn-1", factorytest.CopilotSay("All done."), factorytest.CopilotResult(0))

	wantKind(t, o, harness.Done)
	if o.LastText != "All done." {
		t.Errorf("the last text is %q, want All done.", o.LastText)
	}
	if !o.Ended || o.ExitSummary != "exit 0, result exit 0" {
		t.Errorf("the Turn ended %q (ended: %t), want exit 0, result exit 0, ended", o.ExitSummary, o.Ended)
	}
}

func TestATurnFailsWithoutAResultOrWithANonZeroOne(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		steps          []factorytest.Step
		summary, ended string
	}{
		"no result":       {[]factorytest.Step{factorytest.CopilotSay("Hmm."), factorytest.Exit(1)}, "exit 1, no result", "exit 1, with no result"},
		"a failed result": {[]factorytest.Step{factorytest.CopilotResult(1), factorytest.Exit(1)}, "exit 1, result exit 1", "exit 1, result exitCode 1"},
		"exit 1":          {[]factorytest.Step{factorytest.CopilotResult(0), factorytest.Exit(1)}, "exit 1, result exit 0", "exit 1, result exitCode 0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})

			o := tt.run("turn-1", tc.steps...)

			wantKind(t, o, harness.Failed)
			if o.ExitSummary != tc.summary || o.ExitDetail != tc.ended {
				t.Errorf("the Turn ended %q (%q), want %q (%q)", o.ExitSummary, o.ExitDetail, tc.summary, tc.ended)
			}
		})
	}
}

func TestAStoppedTurnEndsStopped(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	tt.h.Script("turn-1", factorytest.Wait(), factorytest.CopilotResult(0))
	stop, cancel := context.WithCancel(context.Background())
	ran := make(chan harness.Outcome)
	go func() { ran <- tt.harness.Run(stop, tt.turn("turn-1")) }()
	tt.h.WaitFor("copilot to start", func() bool { return len(tt.h.Calls()) == 1 })

	cancel()

	wantKind(t, <-ran, harness.Stopped)
}

func TestATurnPassesThePromptSessionChoiceFoldersToolsAndMCPConfigThenTheHarnessArgs(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		resume  bool
		bypass  bool
		session []string
		allow   []string
	}{
		"start":                {session: []string{"--session-id", "S"}},
		"resume, allowing all": {resume: true, bypass: true, session: []string{"--resume=S"}, allow: []string{"--allow-all"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{bypass: tc.bypass, args: []string{"--no-color"}})
			tt.h.Script("turn-1", factorytest.CopilotResult(0))
			turn := tt.turn("turn-1")
			turn.Resume = tc.resume
			turn.Model, turn.Effort = "gpt-5", "high"
			turn.Permissions = factorytest.Permissions(t, []string{"shell(git:*)", "write"}, []string{"shell(git push:*)"})
			turn.AddDirs = []string{"../spec"}

			wantKind(t, tt.harness.Run(context.Background(), turn), harness.Done)

			want := []string{"-p", turn.Prompt, "--output-format", "json"}
			for _, a := range tc.session {
				want = append(want, strings.ReplaceAll(a, "S", turn.Session))
			}
			want = append(want, "--model", "gpt-5", "--reasoning-effort", "high", "--add-dir", "../spec",
				"--allow-tool", "code-central", "--allow-tool", "shell(git:*)", "--allow-tool", "write", "--deny-tool", "shell(git push)")
			want = append(want, tc.allow...)
			want = append(want, "--additional-mcp-config", mcpConfig, "--usage-output-file", filepath.Join(tt.root, turn.Session, "usage.json"), "--no-color")
			if got := tt.call(t).Args; !slices.Equal(got, want) {
				t.Errorf("copilot got the args\n%q\nwant\n%q", got, want)
			}
		})
	}
}

func TestATurnWithNoChoicePermissionsOrFoldersPassesNoneOfTheirFlags(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})

	wantKind(t, tt.run("turn-1", factorytest.CopilotResult(0)), harness.Done)

	c := tt.call(t)
	for _, flag := range []string{"--model", "--reasoning-effort", "--add-dir", "--allow-all", "--deny-tool"} {
		if c.Has(flag) {
			t.Errorf("copilot got %s in %q", flag, c.Args)
		}
	}
	if got, _ := c.Flag("--allow-tool"); got != "code-central" || strings.Count(strings.Join(c.Args, "\n"), "--allow-tool") != 1 {
		t.Errorf("args %q; want only Code Central's tools allowed", c.Args)
	}
}

func TestATurnsSystemPromptIsWrittenAsItsSessionsInstructions(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	tt.h.Setenv("COPILOT_CUSTOM_INSTRUCTIONS_DIRS", "/somewhere/else")
	tt.h.Script("turn-1", factorytest.CopilotResult(0))
	turn := tt.turn("turn-1")
	turn.SystemPrompt = "You work on Tickets."

	wantKind(t, tt.harness.Run(context.Background(), turn), harness.Done)

	c := tt.call(t)
	if dir := filepath.Join(tt.root, turn.Session); c.Env["COPILOT_CUSTOM_INSTRUCTIONS_DIRS"] != dir {
		t.Errorf("COPILOT_CUSTOM_INSTRUCTIONS_DIRS=%q, want %q", c.Env["COPILOT_CUSTOM_INSTRUCTIONS_DIRS"], dir)
	}
	if c.SystemPrompt != "You work on Tickets." {
		t.Errorf("copilot's instructions are %q, want the system prompt", c.SystemPrompt)
	}
	if c.Env["GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS"] != "true" {
		t.Errorf("GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=%q, want true", c.Env["GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS"])
	}
}

func TestATurnWhoseInstructionsCantBeWrittenFailsBeforeCopilotStarts(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	turn := tt.turn("turn-1")
	if err := os.WriteFile(filepath.Join(tt.root, turn.Session), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}

	o := tt.harness.Run(context.Background(), turn)

	wantKind(t, o, harness.Failed)
	if o.StartErr == nil {
		t.Error("the outcome has no start error")
	}
	if lines := tt.lines.Got(); len(lines) != 1 || !strings.HasPrefix(lines[0], "can't write copilot's instructions: ") {
		t.Errorf("the line function got %q, want one can't write copilot's instructions line", lines)
	}
	if calls := tt.h.Calls(); len(calls) != 0 {
		t.Errorf("copilot ran: %+v", calls)
	}
}

func TestATurnWhoseCopilotCantStartFailsSayingWhy(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	h := copilot.New(copilot.Options{Path: filepath.Join(t.TempDir(), "no-copilot"), InstructionsRoot: tt.root})

	o := h.Run(context.Background(), tt.turn("turn-1"))

	wantKind(t, o, harness.Failed)
	if lines := tt.lines.Got(); o.StartErr == nil || len(lines) != 1 || !strings.HasPrefix(lines[0], "can't start copilot: ") {
		t.Errorf("start error %v, lines %q; want one can't start copilot line", o.StartErr, lines)
	}
}

func TestATurnsJSONEventsBecomeSessionEvents(t *testing.T) {
	t.Parallel()
	tt := newTurnTest(t, options{})
	long := strings.Repeat("é", 3000)

	tt.run("turn-1",
		factorytest.CopilotSay("I'll look."),
		factorytest.CopilotToolCall("c1", "code-central-get_ticket", `{"ticket":"acme-1"}`),
		factorytest.CopilotToolResult("c1", long, true),
		factorytest.CopilotToolCall("c2", "bash", `{"command":"  \n","description":"   "}`),
		factorytest.CopilotToolResult("c2", "denied", false),
		factorytest.CopilotResult(0),
	)

	type event struct {
		Kind                  api.SessionEventKind
		Text, Tool, ToolUseID string
		IsError, Truncated    bool
	}
	var got []event
	for _, e := range tt.events {
		got = append(got, event{e.Kind, e.Text, e.Tool, e.ToolUseID, e.IsError, e.Truncated})
	}
	want := []event{
		{Kind: api.EventText, Text: "I'll look."},
		{Kind: api.EventToolCall, Text: "code-central-get_ticket: acme-1", Tool: "code-central-get_ticket", ToolUseID: "c1"},
		{Kind: api.EventToolResult, Text: strings.Repeat("é", 2048), Tool: "code-central-get_ticket", ToolUseID: "c1", Truncated: true},
		{Kind: api.EventToolCall, Text: "bash", Tool: "bash", ToolUseID: "c2"},
		{Kind: api.EventToolResult, Text: "denied", Tool: "bash", ToolUseID: "c2", IsError: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Session Events\n got %+v\nwant %+v", got, want)
	}
}

func TestCopilotIsNamedAndPointsTheBaseAtItsMCPConfig(t *testing.T) {
	t.Parallel()
	h := copilot.New(copilot.Options{})
	if h.Name() != "copilot" || h.DisplayName() != "Copilot CLI" || h.MCPConfig() != ".mcp.json" {
		t.Errorf("named %q, %q, MCP config %q", h.Name(), h.DisplayName(), h.MCPConfig())
	}
}

func TestCheckArgsRefusesTheFlagsTheFactorySetsItself(t *testing.T) {
	t.Parallel()
	h := copilot.New(copilot.Options{})
	for arg, want := range map[string]string{
		"--allow-all":             "--allow-all can't be a Harness Arg: use --bypass-permissions",
		"--yolo":                  "--yolo can't be a Harness Arg: use --bypass-permissions",
		"--model=gpt-5":           "--model=gpt-5 can't be a Harness Arg: use the Factory's --model",
		"--reasoning-effort":      "--reasoning-effort can't be a Harness Arg: use the Factory's --effort",
		"--resume=abc":            "--resume=abc can't be a Harness Arg: the Factory sets --resume itself",
		"--additional-mcp-config": "--additional-mcp-config can't be a Harness Arg: the Factory sets --additional-mcp-config itself",
		"--usage-output-file":     "--usage-output-file can't be a Harness Arg: the Factory sets --usage-output-file itself",
		"-p":                      "-p can't be a Harness Arg: the Factory sets -p itself",
		"--allow-tool=write":      "--allow-tool=write can't be a Harness Arg: set Permissions in Project Options",
		"--deny-tool":             "--deny-tool can't be a Harness Arg: set Permissions in Project Options",
		"--":                      "a -- among the Harness Args: copilot would take what follows as its prompt",
	} {
		if err := h.CheckArgs([]string{"--no-color", arg}); err == nil || err.Error() != want {
			t.Errorf("CheckArgs(%q) = %v, want %q", arg, err, want)
		}
	}
	if err := h.CheckArgs([]string{"--no-color", "--log-level", "debug"}); err != nil {
		t.Errorf("CheckArgs refuses flags it doesn't set: %v", err)
	}
}

func TestLocateFindsCopilotOnThePath(t *testing.T) {
	t.Parallel()
	path, err := copilot.Locate(func(name string) (string, bool) {
		if name != "copilot" {
			t.Errorf("looked for %q, want copilot", name)
		}
		return "/bin/copilot.exe", true
	})
	if err != nil || path != "/bin/copilot.exe" {
		t.Fatalf("Locate = %q, %v; want /bin/copilot.exe", path, err)
	}
	if _, err := copilot.Locate(func(string) (string, bool) { return "", false }); err == nil || err.Error() != "copilot isn't on PATH" {
		t.Errorf("Locate fails with %v, want copilot isn't on PATH", err)
	}
}

func TestLocateRefusesTheNpmCmdShimOnWindows(t *testing.T) {
	t.Parallel()
	_, err := copilot.Locate(func(string) (string, bool) { return `C:\npm\copilot.cmd`, true })
	if runtime.GOOS != "windows" {
		if err != nil {
			t.Errorf("Locate refuses %v; any copilot does on Unix", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), "copilot.cmd, like the npm shim copilot.cmd, can't carry a multi-line prompt") {
		t.Errorf("Locate fails with %v, want the shim refused", err)
	}
}

func TestTheResumeCommandResumesTheSessionWithTheOtherWorktreesAndCodeCentralsMCPConfig(t *testing.T) {
	t.Parallel()
	h := copilot.New(copilot.Options{})
	const mcp = ` --additional-mcp-config "$(code-central copilot-mcp)"`
	if got, want := h.ResumeCommand("s1", nil), `copilot --resume=s1`+mcp; got != want {
		t.Errorf("Resume Command %q, want %q", got, want)
	}
	if got, want := h.ResumeCommand("s1", []string{"/wt/api", "/wt/my web"}), `copilot --resume=s1 --add-dir /wt/api --add-dir "/wt/my web"`+mcp; got != want {
		t.Errorf("Resume Command %q, want %q", got, want)
	}
}

func TestTheSkillPromptRunsTheSkillAsASlashCommandAndNoToolNeedsLoading(t *testing.T) {
	t.Parallel()
	h := copilot.New(copilot.Options{})
	if got, want := h.SkillPrompt("implement", "acme-12"), "/implement acme-12"; got != want {
		t.Errorf("Skill prompt %q, want %q", got, want)
	}
	if got := h.ToolLoadingNote(); got != "" {
		t.Errorf("Tool loading note %q, want none", got)
	}
}

func TestATurnsModelAliasIsTranslatedAndAnyOtherModelPassesThrough(t *testing.T) {
	t.Parallel()
	for model, want := range map[string]string{
		"opus": "claude-opus-5.5", "sonnet": "claude-sonnet-5.5", "haiku": "claude-haiku-5.5",
		"gpt-5": "gpt-5", "claude-sonnet-5": "claude-sonnet-5",
	} {
		t.Run(model, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{})
			tt.h.Script("turn-1", factorytest.CopilotResult(0))
			turn := tt.turn("turn-1")
			turn.Model = model

			wantKind(t, tt.harness.Run(context.Background(), turn), harness.Done)

			if got, _ := tt.call(t).Flag("--model"); got != want {
				t.Errorf("copilot got --model %q, want %q", got, want)
			}
		})
	}
}

func TestDiscoverReportsTheAliasesAndEffortLevelsAndWarnsItCantFindMore(t *testing.T) {
	t.Parallel()
	var warned []string
	got := copilot.New(copilot.Options{}).Discover("", func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) })

	if want := []string{"opus", "sonnet", "haiku"}; !slices.Equal(got.Aliases, want) {
		t.Errorf("aliases %q, want %q", got.Aliases, want)
	}
	if want := []string{"low", "medium", "high", "xhigh", "max"}; !slices.Equal(got.Efforts, want) {
		t.Errorf("efforts %q, want %q", got.Efforts, want)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "can't list") {
		t.Errorf("warnings %q, want one that copilot can't list more", warned)
	}
}
