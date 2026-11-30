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

// ownSession readies c's session for a resume: when another Harness
// started it, it gives c a new one and returns the briefing that starts
// it. ok is false when the new session couldn't be recorded, so the
// resume waits a poll.
func (f *factory) ownSession(ctx context.Context, c claim) (_ claim, briefing string, ok bool) {
	if startedBy(c.Harness) == f.harness.Name() {
		return c, "", true
	}
	return f.newSession(ctx, c)
}

// resumeTurn starts c's next Turn with prompt: in its session, or, after
// ownSession gave it a new one, there, after the briefing.
func (f *factory) resumeTurn(ctx context.Context, c claim, mc turnChoice, briefing, prompt string) {
	t := harness.Turn{Dir: f.repos.worktree(c.Ticket), Resume: true, Prompt: prompt}
	if briefing != "" {
		t.Resume, t.Prompt = false, briefing+"\n\n"+prompt
		c.Harness = f.harness.Name()
		if err := f.updateClaim(c.ClaimID, func(saved *claim) { saved.Harness = c.Harness }); err != nil {
			f.claimf(c, "%s: can't write the state file: %v", c.Ticket, err)
		}
	}
	f.startTurn(ctx, c, turnInput{Turn: t, Choice: mc})
}

// newSession gives c a new session, with the system prompt and first
// prompt a Claim's start briefs it with, recorded through set_session
// and then the state file. The allowed tools and a denials Round, being
// the old Harness's rules, are dropped. The recorded Harness changes when
// the session's first Turn starts, so one that never starts is replaced
// again.
func (f *factory) newSession(ctx context.Context, c claim) (claim, string, bool) {
	old, oldHarness := c.SessionID, startedBy(c.Harness)
	stage := f.claimInfo(c).stage
	ws := f.repos.worktreesNamed(c.Ticket, workBranch(stage, c.Ticket))
	guide := f.stageGuide(ctx, nil, stage)
	c.SessionID, c.AllowedTools, c.Denials = newSessionID(), []string{}, nil
	var briefing string
	c.SystemPrompt, briefing = f.briefing(c, stage, ws, guide, nil, false)
	wt := ws.home().path
	resume := f.harness.ResumeCommand(c.SessionID, c.AddDirs)
	if _, err := f.client.SetSession(ctx, f.project, api.SetSessionInput{Ticket: api.Ref(c.Ticket), ClaimID: c.ClaimID, SessionID: c.SessionID, WorkingDir: &wt, ResumeCommand: &resume}); err != nil {
		f.claimf(c, "%s: set_session: %v: waiting a poll before resuming", c.Ticket, err)
		return c, "", false
	}
	err := f.updateClaim(c.ClaimID, func(saved *claim) {
		saved.SessionID, saved.SystemPrompt, saved.AllowedTools, saved.Denials = c.SessionID, c.SystemPrompt, c.AllowedTools, nil
	})
	if err != nil {
		f.claimf(c, "%s: can't write the state file: %v", c.Ticket, err)
	}
	f.claimf(c, "%s: session %s was started by %s: starting session %s under %s; resume: %s", c.Ticket, old, oldHarness, c.SessionID, f.harness.Name(), resume)
	return c, briefing, true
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
