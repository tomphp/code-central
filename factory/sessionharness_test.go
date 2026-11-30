package factory_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
)

// stateClaim is ticket's Claim as the state file holds it.
func stateClaim(t *testing.T, h *factorytest.Rig, ticket string) map[string]any {
	t.Helper()
	for _, c := range stateDoc(t, h)["claims"].([]any) {
		if c := c.(map[string]any); c["ticket"] == ticket {
			return c
		}
	}
	t.Fatalf("the state file holds no Claim on %s", ticket)
	return nil
}

func stateDoc(t *testing.T, h *factorytest.Rig) map[string]any {
	t.Helper()
	b, err := h.ReadStateFile()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return doc
}

func TestAClaimStartedUnderClaudeStartsANewSessionWhenTheFactoryRestartsUnderCopilot(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Cut off")
	h.Script(id, factorytest.Wait())
	r := h.Start()
	first := h.WantCalls(1)[0]
	if got := stateClaim(t, h, id)["harness"]; got != "claude" {
		t.Errorf("state file's Claim harness %v, want claude", got)
	}
	r.StopKeepingClaims()

	h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.CopilotResult(0))
	r = h.Start("--harness", "copilot")
	h.WantCalls(2)
	c := lastCall(h, id)
	if c.Harness != "copilot" || c.Claim != first.Claim {
		t.Fatalf("%s ran under Claim %s; want copilot under the same Claim %s", c.Harness, c.Claim, first.Claim)
	}
	session, _ := c.Flag("--session-id")
	if session == "" || session == first.Session || c.Has("--resume="+first.Session) {
		t.Errorf("args %q; want a new session, not claude's %s resumed", c.Args, first.Session)
	}
	if !strings.HasPrefix(c.Prompt, "/implement "+id) || !strings.Contains(c.Prompt, "Your last turn was cut off; carry on.") {
		t.Errorf("prompt %q; want the first-Turn briefing, then the cut-off prompt", c.Prompt)
	}
	if !strings.Contains(c.SystemPrompt, "Claim: "+first.Claim) || strings.Contains(c.SystemPrompt, "ToolSearch") {
		t.Errorf("instructions %q; want copilot's own system prompt for the Claim", c.SystemPrompt)
	}
	claim := h.Ticket(id).Claims[0]
	if want := "copilot --resume=" + session + ` --additional-mcp-config "$(code-central copilot-mcp)"`; claim.SessionID != session || claim.ResumeCommand != want {
		t.Errorf("Claim's session %q and Resume Command %q, want %q and %q", claim.SessionID, claim.ResumeCommand, session, want)
	}
	if got := stateClaim(t, h, id); got["harness"] != "copilot" || got["session_id"] != session {
		t.Errorf("state file's Claim %v; want session %s under copilot", got, session)
	}
	r.WantOutput(id + ": session " + first.Session + " was started by claude: starting session " + session + " under copilot")

	h.Continue(id)
	r.Settle()
	h.WantState(id, domain.InReview)
}

func TestANewSessionWhoseSetSessionFailsWaitsAPollAndStartsNothing(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Cut off")
	h.Script(id, factorytest.Wait())
	r := h.Start()
	first := h.WantCalls(1)[0]
	r.StopKeepingClaims()

	h.SetFailing("/set_session")
	h.Script(id, factorytest.Finish("Done."), factorytest.CopilotResult(0))
	r = h.Start("--harness", "copilot")
	r.PollUntil("a refused set_session", func() bool { return strings.Contains(r.Stdout(), id+": set_session: ") })
	r.Poll()
	if calls := h.Calls(); len(calls) != 1 {
		t.Fatalf("ran %d turns while set_session failed, want none", len(calls)-1)
	}
	if got := stateClaim(t, h, id); got["session_id"] != first.Session || got["harness"] != "claude" {
		t.Errorf("state file's Claim %v; want claude's session %s kept", got, first.Session)
	}

	h.SetFailing("")
	r.Poll()
	r.Settle()
	h.WantState(id, domain.InReview)
	if c := lastCall(h, id); c.Harness != "copilot" || c.Session == first.Session || h.Ticket(id).Claims[0].SessionID != c.Session {
		t.Errorf("copilot ran session %s, Claim holds %s; want a new session on both", c.Session, h.Ticket(id).Claims[0].SessionID)
	}
}

func TestAnAnsweredClaimStartedUnderCopilotStartsANewSessionWithTheAnswersWhenTheFactoryRestartsUnderClaude(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Ask first")
	h.Script(id, factorytest.PostRound("Which colour?"), factorytest.CopilotResult(0))
	r := h.Start("--harness", "copilot")
	h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")
	first := h.WantCalls(1)[0]
	r.StopKeepingClaims()

	h.Answer(id, "Blue")
	h.Script(id, factorytest.Wait(), factorytest.Finish("Painted it blue."), factorytest.Result("success"))
	r = h.Start()
	h.WantCalls(2)
	c := lastCall(h, id)
	if c.Harness != "claude" || c.Claim != first.Claim {
		t.Fatalf("%s ran under Claim %s; want claude under the same Claim %s", c.Harness, c.Claim, first.Claim)
	}
	session, _ := c.Flag("--session-id")
	if session == "" || session == first.Session || c.Has("--resume") {
		t.Errorf("args %q; want a new session, not copilot's %s resumed", c.Args, first.Session)
	}
	if !strings.HasPrefix(c.Prompt, "/implement "+id) || !strings.Contains(c.Prompt, "Answer: Blue") {
		t.Errorf("prompt %q; want the first-Turn briefing, then the answers", c.Prompt)
	}
	if !strings.Contains(c.SystemPrompt, "ToolSearch") {
		t.Errorf("system prompt %q; want claude's own, which loads its deferred tools", c.SystemPrompt)
	}
	if claim := h.Ticket(id).Claims[0]; claim.SessionID != session || claim.ResumeCommand != "claude --resume "+session {
		t.Errorf("Claim's session %q and Resume Command %q, want %q and claude --resume %s", claim.SessionID, claim.ResumeCommand, session, session)
	}
	if got := stateClaim(t, h, id); got["harness"] != "claude" || got["session_id"] != session {
		t.Errorf("state file's Claim %v; want session %s under claude", got, session)
	}

	h.Continue(id)
	r.Settle()
	h.WantState(id, domain.InReview)
}

func TestAClaimInAStateFileWithNoHarnessResumesItsSessionUnderClaude(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Cut off")
	h.Script(id, factorytest.Wait())
	r := h.Start()
	first := h.WantCalls(1)[0]
	r.StopKeepingClaims()
	doc := stateDoc(t, h)
	for _, c := range doc["claims"].([]any) {
		delete(c.(map[string]any), "harness")
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.StateFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}

	h.Script(id, factorytest.Finish("Done."), factorytest.Result("success"))
	h.Start()
	h.WantState(id, domain.InReview)
	if c := lastCall(h, id); !c.Has("--resume") || c.Session != first.Session {
		t.Errorf("args %q; want claude's session %s resumed", c.Args, first.Session)
	}
}

func TestAChatStartedUnderClaudeStartsANewSessionWhenTheFactoryRestartsUnderCopilot(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start()
	h.SendChat("First")
	first := h.WaitForReply()
	if got := stateDoc(t, h)["chat"]; got == nil || got.(map[string]any)["harness"] != "claude" {
		t.Errorf("state file's Chat %v, want its session under claude", got)
	}
	r.StopKeepingClaims()

	h.Start("--harness", "copilot")
	h.SendChat("Second")
	cv := h.WaitForReply()
	c := chatCalls(h)[1]
	session, _ := c.Flag("--session-id")
	if c.Harness != "copilot" || session == "" || session == first.SessionID || c.Has("--resume="+first.SessionID) {
		t.Errorf("%s ran %q; want copilot in a new session, not claude's %s resumed", c.Harness, c.Args, first.SessionID)
	}
	if c.Prompt != "Second" || c.Dir != chatWorktree(h) {
		t.Errorf("ran %q in %s, want Second in the Chat worktree", c.Prompt, c.Dir)
	}
	if want := "cd " + chatWorktree(h) + ` && copilot --resume=` + session + ` --additional-mcp-config "$(code-central copilot-mcp)"`; cv.SessionID != session || cv.ResumeCommand != want {
		t.Errorf("Conversation's session %q and Resume Command %q, want %q and %q", cv.SessionID, cv.ResumeCommand, session, want)
	}
	if got := stateDoc(t, h)["chat"].(map[string]any); got["harness"] != "copilot" || got["session_id"] != session {
		t.Errorf("state file's Chat %v; want session %s under copilot", got, session)
	}
}

func TestAChatStartedUnderCopilotStartsANewSessionWhenTheFactoryRestartsUnderClaude(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start("--harness", "copilot")
	h.SendChat("First")
	first := h.WaitForReply()
	r.StopKeepingClaims()

	h.Start()
	h.SendChat("Second")
	cv := h.WaitForReply()
	c := chatCalls(h)[1]
	session, _ := c.Flag("--session-id")
	if c.Harness != "claude" || session == "" || session == first.SessionID || c.Has("--resume") {
		t.Errorf("%s ran %q; want claude in a new session, not copilot's %s resumed", c.Harness, c.Args, first.SessionID)
	}
	if want := "cd " + chatWorktree(h) + " && claude --resume " + session; cv.SessionID != session || cv.ResumeCommand != want {
		t.Errorf("Conversation's session %q and Resume Command %q, want %q and %q", cv.SessionID, cv.ResumeCommand, session, want)
	}
	if got := stateDoc(t, h)["chat"].(map[string]any); got["harness"] != "claude" || got["session_id"] != session {
		t.Errorf("state file's Chat %v; want session %s under claude", got, session)
	}
}

func TestAChatSessionTheStateFileDoesntHoldResumesUnderClaude(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start()
	h.SendChat("First")
	first := h.WaitForReply()
	r.StopKeepingClaims()
	if err := os.WriteFile(h.StateFile(), []byte(`{"claims":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	h.Start()
	h.SendChat("Second")
	h.WaitForReply()
	if c := chatCalls(h)[1]; !c.Has("--resume") || c.Session != first.SessionID {
		t.Errorf("args %q; want claude's session %s resumed", c.Args, first.SessionID)
	}
}
