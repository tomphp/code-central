package factory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
)

func TestACopilotTurnIsPromptedInJSONReachingCodeCentralWithTheSystemPromptAsInstructions(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.Setenv("CLAUDE_CODE_SESSION_ID", "the-session-around-the-factory")
	id := h.ReadyTicket("Work")
	h.Script(id, factorytest.Finish("Done."), factorytest.CopilotResult(0))
	h.Start("--harness", "copilot", "--", "--no-color")
	h.WantState(id, domain.InReview)

	c := h.WantCalls(1)[0]
	if c.Harness != "copilot" || c.Session == "" || c.Ticket != id || c.Claim == "" {
		t.Fatalf("%s ran in session %q on %q under Claim %q; want copilot on %s", c.Harness, c.Session, c.Ticket, c.Claim, id)
	}
	if p, _ := c.Flag("-p"); p == "" || p != c.Prompt {
		t.Errorf("args %q: want the prompt after -p", c.Args)
	}
	if f, _ := c.Flag("--output-format"); f != "json" {
		t.Errorf("--output-format %q, want json", f)
	}
	if s, _ := c.Flag("--session-id"); s != c.Session {
		t.Errorf("--session-id %q, want the Claim's session %s", s, c.Session)
	}
	want := `{"mcpServers":{"code-central":{"type":"http","url":"` + h.URL + `/p/acme/mcp"}}}`
	if got, _ := c.Flag("--additional-mcp-config"); got != want {
		t.Errorf("--additional-mcp-config %s, want %s", got, want)
	}
	if got, _ := c.Flag("--allow-tool"); got != "code-central" {
		t.Errorf("--allow-tool %q, want Code Central's tools allowed", got)
	}
	if last := c.Args[len(c.Args)-1]; last != "--no-color" {
		t.Errorf("args %q: want the Harness Args last", c.Args)
	}

	if v := c.Env["GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS"]; v != "true" {
		t.Errorf("GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=%q, want true so the repo's hooks run", v)
	}
	if v, ok := c.Env["CLAUDE_CODE_SESSION_ID"]; ok {
		t.Errorf("CLAUDE_CODE_SESSION_ID=%q reached copilot; want it dropped", v)
	}
	dir := c.Env["COPILOT_CUSTOM_INSTRUCTIONS_DIRS"]
	if dir == "" || strings.HasPrefix(dir, h.Worktree(id)) || strings.HasPrefix(dir, h.Repo) {
		t.Errorf("COPILOT_CUSTOM_INSTRUCTIONS_DIRS=%q; want a folder of the Factory's own, outside the repo", dir)
	}
	if !strings.Contains(c.SystemPrompt, "Ticket: "+id+"\n") || !strings.Contains(c.SystemPrompt, "Claim: "+c.Claim) {
		t.Errorf("instructions %q; want the system prompt naming the Ticket and Claim", c.SystemPrompt)
	}
}

func TestACopilotTurnsInstructionsAreWrittenAgainOnEveryTurn(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Ask first")
	h.Script(id, factorytest.PostRound("Which colour?"), factorytest.CopilotResult(0))
	r := h.Start("--harness", "copilot")
	h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")
	first := h.WantCalls(1)[0]
	instructions, err := filepath.Glob(filepath.Join(first.Env["COPILOT_CUSTOM_INSTRUCTIONS_DIRS"], ".github", "instructions", "*.instructions.md"))
	if err != nil || len(instructions) != 1 {
		t.Fatalf("instructions files %q (%v); want one", instructions, err)
	}
	if err := os.WriteFile(instructions[0], []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.Script(id, factorytest.Finish("Painted it blue."), factorytest.CopilotResult(0))
	h.Answer(id, "Blue")
	r.Poll()
	h.WantState(id, domain.InReview)
	c := h.WantCalls(2)[1]
	if !c.Has("--resume="+first.Session) || c.Has("--session-id") {
		t.Errorf("args %q; want session %s resumed", c.Args, first.Session)
	}
	if !strings.Contains(c.SystemPrompt, "Claim: "+first.Claim) {
		t.Errorf("instructions %q on the second Turn; want them written again", c.SystemPrompt)
	}
}

func TestACopilotTurnsJSONEventsArePostedAsSessionEvents(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Paint the shed")
	h.Script(id,
		factorytest.CopilotSay("I'll paint the shed."),
		factorytest.CopilotSay("  \n"),
		factorytest.CopilotToolCall("call_1", "bash", `{"command":"go test ./...\necho done","description":"Run the tests"}`),
		factorytest.CopilotToolResult("call_1", "ok", true),
		factorytest.CopilotToolCall("call_2", "view", `{"path":"shed/paint.go"}`),
		factorytest.CopilotToolResult("call_2", "no such file", false),
		factorytest.Finish("Done."),
		factorytest.CopilotResult(0),
	)
	r := h.Start("--harness", "copilot")
	h.WantState(id, domain.InReview)
	r.WantOutput(id + " turn ended")
	r.Poll()

	want := []event{
		{Kind: "factory", Text: line(t, r, id+" claimed")},
		{Kind: "text", Text: "I'll paint the shed."},
		{Kind: "tool_call", Text: "bash: go test ./...", Tool: "bash", ToolUseID: "call_1"},
		{Kind: "tool_result", Text: "ok", Tool: "bash", ToolUseID: "call_1"},
		{Kind: "tool_call", Text: "view: shed/paint.go", Tool: "view", ToolUseID: "call_2"},
		{Kind: "tool_result", Text: "no such file", Tool: "view", ToolUseID: "call_2", IsError: true},
		{Kind: "factory", Text: line(t, r, id+" turn ended")},
	}
	if got := events(h.Transcript(id, 1)); !slices.Equal(got, want) {
		t.Errorf("Transcript\n got %+v\nwant %+v", got, want)
	}
}

func TestACopilotTurnWithBypassAllowsAllTools(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Anything goes")
	h.Start("--harness", "copilot", "--bypass-permissions")
	h.WantState(id, domain.InReview)
	if c := h.WantCalls(1)[0]; !c.Has("--allow-all") {
		t.Errorf("args %q; want --allow-all", c.Args)
	}
}

func TestTheFactoryOnCopilotStillRefusesToStartWhenMCPJSONIsNotCommitted(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.Untrack(".mcp.json")
	refuses(t, h, h.Repo, ".mcp.json isn't committed", "--harness", "copilot")
}

func TestTheFactoryRefusesACopilotHarnessArgItSetsItself(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	refuses(t, h, h.Repo, "--allow-all can't be a Harness Arg: use --bypass-permissions", "--harness", "copilot", "--", "--allow-all")
}

// copilotStopSignals is what a stopped copilot turn gets: SIGINT ends it
// on Unix; Windows has no SIGINT for it, so a BREAK it ignores, then the
// kill.
func copilotStopSignals() []string {
	if runtime.GOOS == "windows" {
		return []string{"BREAK"}
	}
	return []string{"INT"}
}

func TestAHumansStopEndsACopilotTurnAndKeepsTheClaim(t *testing.T) {
	t.Parallel()
	h := wakingRig(t)
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--harness", "copilot")
	h.WantCalls(1)

	stop(t, h, id)
	if runtime.GOOS == "windows" {
		r.PassKillGrace()
	}
	r.Settle()

	if got := h.Signals(id); !slices.Equal(got, copilotStopSignals()) {
		t.Errorf("the turn got %q, want %q", got, copilotStopSignals())
	}
	wantHeld(t, h, id)
	r.WantOutput(id + ": stopped by the human: stopping its turn (Claim kept)")
}

func TestASecondCopilotChatMessageResumesTheSessionAndWritesTheChatInstructionsAgain(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.Start("--harness", "copilot")
	h.SendChat("First")
	first := h.WaitForReply()
	if want := "cd " + chatWorktree(h) + ` && copilot --resume=` + first.SessionID + ` --additional-mcp-config "$(code-central copilot-mcp)"`; first.ResumeCommand != want {
		t.Errorf("Resume Command %q, want %q", first.ResumeCommand, want)
	}

	h.SendChat("Second")
	cv := h.WaitForReply()

	calls := chatCalls(h)
	if len(calls) != 2 {
		t.Fatalf("Chat calls %+v, want two", calls)
	}
	c := calls[1]
	if !c.Has("--resume="+first.SessionID) || c.Has("--session-id") {
		t.Errorf("args %q; want session %s resumed", c.Args, first.SessionID)
	}
	if c.Dir != chatWorktree(h) || c.Prompt != "Second" {
		t.Errorf("ran %q in %s, want Second in the Chat worktree", c.Prompt, c.Dir)
	}
	if !strings.Contains(c.SystemPrompt, "a Chat from the Code Central UI") {
		t.Errorf("resume's instructions %q, want the Chat instructions", c.SystemPrompt)
	}
	if cv.SessionID != first.SessionID || reply(cv).Outcome != api.ChatDone {
		t.Errorf("Conversation %+v, want the same session and a done reply", cv)
	}
}

func TestSIGTERMStopsACopilotTurnAndKeepsTheClaim(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--harness", "copilot")
	h.WantCalls(1)

	r.Signal(syscall.SIGTERM)
	if code := r.Exited(); code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
	if got := h.Signals(id); !slices.Equal(got, copilotStopSignals()) {
		t.Errorf("the turn got %q, want %q", got, copilotStopSignals())
	}
	tk := h.Ticket(id)
	if tk.State != domain.InProgress || len(tk.Claims) != 1 || tk.Claims[0].Ended != nil || len(tk.FailureReports) != 0 {
		t.Errorf("%s is %s with Claims %+v and %d Failure Reports; want its one Claim kept, In Progress, never failed", id, tk.State, tk.Claims, len(tk.FailureReports))
	}
	if got := stateClaims(t, h); !slices.Equal(got, []string{h.Calls()[0].Claim}) {
		t.Errorf("state file holds %q, want the kept Claim", got)
	}
}

func TestACopilotTurnGetsCopilotsIDForAModelAliasAndAnyOtherModelUnchanged(t *testing.T) {
	t.Parallel()
	for model, want := range map[string]string{"sonnet": "claude-sonnet-5.5", "gpt-5": "gpt-5"} {
		t.Run(model, func(t *testing.T) {
			t.Parallel()
			h := factorytest.New(t, factorytest.FakeGit())
			id := h.ReadyTicket("Work")
			h.Start("--harness", "copilot", "--model", model)
			h.WantState(id, domain.InReview)
			if got, _ := h.WantCalls(1)[0].Flag("--model"); got != want {
				t.Errorf("--model %q, want %q", got, want)
			}
		})
	}
}

func TestTheFactoryOnCopilotReportsItsAliasesAndEffortLevels(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.Start("--harness", "copilot")
	wantAccepts(t, wantReport(t, h), []string{"low", "medium", "high", "xhigh", "max"}, []string{"opus", "sonnet", "haiku"}, "", "")
}
