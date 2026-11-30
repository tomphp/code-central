// The fake copilot: Copilot CLI's JSON events, and how it is run.

package factorytest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// interruptedExit is the exit code of a run SIGINT ended.
const interruptedExit = 130

var fakeCopilot = fakeProgram{
	name:          "copilot",
	script:        DefaultCopilotScript,
	chatScript:    DefaultCopilotChatScript,
	started:       `{"type":"session.start","data":{"sessionId":"{{session}}"}}`,
	interruptEnds: true,
	interrupted: []string{
		`{"type":"abort","data":{"reason":"user_initiated"}}`,
		`{"type":"result","sessionId":"{{session}}","exitCode":130}`,
	},
}

// DefaultCopilotScript is what the fake copilot does for a Ticket with no
// Script: finish it, then end the turn with a result.
var DefaultCopilotScript = []Step{Finish("Done."), CopilotResult(0)}

// DefaultCopilotChatScript is what the fake copilot does for a Chat turn
// with no Script: say ChatReply, then end the turn with a result.
var DefaultCopilotChatScript = []Step{CopilotSay(ChatReply), CopilotResult(0)}

// runFakeCopilot is the fake copilot: copilot -p <prompt> [flags]. Its
// system prompt is the instructions files in the folders
// COPILOT_CUSTOM_INSTRUCTIONS_DIRS names.
func runFakeCopilot(data string, args []string) int {
	wd, _ := os.Getwd()
	c := Call{Args: args, Dir: wd}
	c.Prompt, _ = c.Flag("-p")
	c.SystemPrompt = instructions()
	for _, text := range []string{c.SystemPrompt, c.Prompt} {
		if m := ticketLine.FindStringSubmatch(text); m != nil {
			c.Ticket = m[1]
		}
		if m := claimLine.FindStringSubmatch(text); m != nil {
			c.Claim = m[1]
		}
	}
	if s, ok := c.Flag("--session-id"); ok {
		c.Session = s
	}
	if i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "--resume=") }); i >= 0 {
		c.Session = strings.TrimPrefix(args[i], "--resume=")
	}
	return runScript(data, c, fakeCopilot)
}

func instructions() string {
	var out strings.Builder
	for _, dir := range filepath.SplitList(os.Getenv("COPILOT_CUSTOM_INSTRUCTIONS_DIRS")) {
		files, _ := filepath.Glob(filepath.Join(dir, ".github", "instructions", "*.instructions.md"))
		for _, f := range files {
			b, _ := os.ReadFile(f)
			out.Write(b)
		}
	}
	return out.String()
}

// CopilotSay prints an assistant.message event with this text.
func CopilotSay(text string) Step {
	return copilotEvent("assistant.message", map[string]any{"messageId": "m-" + fmt.Sprint(len(text)), "content": text, "toolRequests": []any{}})
}

// CopilotToolCall prints an assistant.message event with no text,
// calling tool with arguments, a JSON object kept as written, as call id.
func CopilotToolCall(id, tool, arguments string) Step {
	return copilotEvent("assistant.message", map[string]any{"messageId": "m-" + id, "content": "", "toolRequests": []map[string]any{
		{"toolCallId": id, "name": tool, "arguments": json.RawMessage(arguments), "type": "function"},
	}})
}

// CopilotToolResult prints the tool.execution_complete event of call id:
// content as its result when it succeeded, else as its error.
func CopilotToolResult(id, content string, success bool) Step {
	data := map[string]any{"toolCallId": id, "success": success}
	if success {
		data["result"] = map[string]string{"content": content, "detailedContent": content}
	} else {
		data["error"] = map[string]string{"message": content, "code": "failure"}
	}
	return copilotEvent("tool.execution_complete", data)
}

// CopilotResult prints the result line copilot ends a run with.
func CopilotResult(exitCode int) Step {
	return Step{Stdout: fmt.Sprintf(`{"type":"result","timestamp":"2026-01-01T00:00:00.000Z","sessionId":"{{session}}","exitCode":%d,"usage":{"premiumRequests":1}}`, exitCode)}
}

func copilotEvent(kind string, data any) Step {
	b, _ := json.Marshal(map[string]any{"type": kind, "data": data, "id": "e-" + kind, "timestamp": "2026-01-01T00:00:00.000Z"})
	return Step{Stdout: string(b)}
}
