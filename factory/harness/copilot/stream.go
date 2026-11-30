// Reading a Turn's JSON events: each as Session Events (ADR 0008), and
// what the Turn ended with.

package copilot

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/harness"
)

// event is the part of a copilot JSON event the Harness reads.
type event struct {
	Type string `json:"type"`
	Data struct {
		// Content and ToolRequests are an assistant.message's.
		Content      string        `json:"content"`
		ToolRequests []toolRequest `json:"toolRequests"`
		// Message is a session.error's.
		Message string `json:"message"`
		// ToolCallID, Success, Result and Error are a
		// tool.execution_complete's.
		ToolCallID string `json:"toolCallId"`
		Success    bool   `json:"success"`
		Result     struct {
			Content string `json:"content"`
		} `json:"result"`
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	} `json:"data"`
	// ExitCode is the result's, the line that ends a run.
	ExitCode int `json:"exitCode"`
}

// toolRequest is one tool call of an assistant.message. MCPServer is the
// server of an MCP tool, which copilot names <server>-<tool>.
type toolRequest struct {
	ID        string          `json:"toolCallId"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	MCPServer string          `json:"mcpServerName"`
}

// readStream reads t's JSON events to their end, telling t of each
// Session Event they map to, in order; now times each.
func readStream(stdout io.Reader, t harness.Turn, now func() time.Time) end {
	var e end
	tools := map[string]toolRequest{}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		var ev event
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		for _, se := range sessionEvents(ev, now(), tools) {
			if se.Kind == api.EventText {
				e.lastText = se.Text
			}
			t.OnEvent(se)
		}
		switch ev.Type {
		case "assistant.message":
			for _, r := range ev.Data.ToolRequests {
				e.reviewCalled = e.reviewCalled || calledReview(r.Name, r.Arguments)
			}
		case "tool.execution_complete":
			if ev.Data.Error.Code == deniedCode {
				r := tools[ev.Data.ToolCallID]
				e.denials = append(e.denials, harness.Denial{Tool: r.Name, Input: r.Arguments, MCPServer: r.MCPServer})
			}
		case "session.error":
			e.sessionError = ev.Data.Message
		case "result":
			e.result = &result{exitCode: ev.ExitCode}
		}
	}
	// A line too long to scan ends the loop early: keep reading so copilot
	// never blocks writing the rest.
	io.Copy(io.Discard, stdout)
	return e
}

// sessionEvents maps one event to its Session Events, seen at now: an
// assistant message's non-blank text and tool calls, and a tool's
// result. Everything else is left out. tools is the Turn's tool calls so
// far by call ID, so a result names its tool.
func sessionEvents(ev event, now time.Time, tools map[string]toolRequest) []api.SessionEvent {
	var out []api.SessionEvent
	switch ev.Type {
	case "assistant.message":
		if strings.TrimSpace(ev.Data.Content) != "" {
			out = append(out, api.SessionEvent{Time: now, Kind: api.EventText, Text: ev.Data.Content})
		}
		for _, r := range ev.Data.ToolRequests {
			tools[r.ID] = r
			summary, _, _ := strings.Cut(strings.TrimSpace(harness.FirstString(r.Arguments)), "\n")
			out = append(out, api.SessionEvent{Time: now, Kind: api.EventToolCall, Text: harness.ToolCall(r.Name, summary), Tool: r.Name, ToolUseID: r.ID})
		}
	case "tool.execution_complete":
		text := ev.Data.Result.Content
		if !ev.Data.Success {
			text = ev.Data.Error.Message
		}
		text, cut := harness.CutToolResult(text)
		out = append(out, api.SessionEvent{Time: now, Kind: api.EventToolResult, Text: text, Tool: tools[ev.Data.ToolCallID].Name, ToolUseID: ev.Data.ToolCallID, IsError: !ev.Data.Success, Truncated: cut})
	}
	return out
}
