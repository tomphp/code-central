// A session belongs to the Harness that started it: one started under
// another Harness can't be resumed, so it is replaced by a new one.

package factory

import (
	"cmp"
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/harness"
)

// unrecordedHarness started every session recorded before the Harness
// was.
const unrecordedHarness = "claude"

// startedBy is the Name of the Harness that started a session recorded
// with recorded.
func startedBy(recorded string) string { return cmp.Or(recorded, unrecordedHarness) }

// resumeTurn starts c's next Turn with prompt: in its session, or, when
// another Harness started it, in a new one briefed as a first Turn is.
func (f *factory) resumeTurn(ctx context.Context, c claim, mc turnChoice, prompt string) {
	t := harness.Turn{Dir: f.repos.worktree(c.Ticket), Resume: true, Prompt: prompt}
	if startedBy(c.Harness) != f.harness.Name() {
		var briefing string
		c, briefing = f.newSession(ctx, c)
		t.Resume, t.Prompt = false, briefing+"\n\n"+prompt
	}
	f.startTurn(ctx, c, turnInput{Turn: t, Choice: mc})
}

// newSession gives c a new session under the Factory's Harness, with the
// system prompt and first prompt it briefs a Claim's start with, and
// records it in the state file and through set_session. The allowed
// tools, being rules of the old Harness, are dropped.
func (f *factory) newSession(ctx context.Context, c claim) (claim, string) {
	old, oldHarness := c.SessionID, startedBy(c.Harness)
	stage := f.claimInfo(c).stage
	ws := f.repos.worktreesNamed(c.Ticket, workBranch(stage, c.Ticket))
	guide := f.stageGuide(ctx, nil, stage)
	c.SessionID, c.Harness, c.AllowedTools = newSessionID(), f.harness.Name(), []string{}
	var briefing string
	c.SystemPrompt, briefing = f.briefing(c, stage, ws, guide, nil, false)
	if err := f.updateClaim(c.ClaimID, func(saved *claim) { *saved = c }); err != nil {
		f.claimf(c, "%s: can't write the state file: %v", c.Ticket, err)
	}
	wt := ws.home().path
	resume := f.harness.ResumeCommand(c.SessionID, c.AddDirs)
	if _, err := f.client.SetSession(ctx, f.project, api.SetSessionInput{Ticket: api.Ref(c.Ticket), ClaimID: c.ClaimID, SessionID: c.SessionID, WorkingDir: &wt, ResumeCommand: &resume}); err != nil {
		f.claimf(c, "%s: set_session: %v", c.Ticket, err)
	}
	f.claimf(c, "%s: session %s was started by %s: starting session %s under %s; resume: %s", c.Ticket, old, oldHarness, c.SessionID, c.Harness, resume)
	return c, briefing
}

// chatSession is the Chat session the Factory last started, and the Name
// of the Harness that started it. A Project has one Conversation at a
// time, so one is all there is to keep.
type chatSession struct {
	SessionID string `json:"session_id"`
	Harness   string `json:"harness"`
}

// chatSessionStartedBy is the Name of the Harness that started the Chat
// session.
func (f *factory) chatSessionStartedBy(session string) string {
	s := f.state
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chat == nil || s.chat.SessionID != session {
		return unrecordedHarness
	}
	return startedBy(s.chat.Harness)
}

// newChatSession starts a new session for t's Conversation, as its first
// turn does or because another Harness started its session, and records
// it.
func (f *factory) newChatSession(t api.ChatTurn) string {
	session := newSessionID()
	if !t.First {
		f.printf("chat: session %s was started by %s: starting session %s under %s", t.SessionID, f.chatSessionStartedBy(t.SessionID), session, f.harness.Name())
	}
	if err := f.startChatSession(session); err != nil {
		f.printf("chat: can't write the state file: %v", err)
	}
	return session
}

// startChatSession records session as the Chat session, started under
// the Factory's Harness.
func (f *factory) startChatSession(session string) error {
	s := f.state
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chat = &chatSession{SessionID: session, Harness: f.harness.Name()}
	return s.write()
}
