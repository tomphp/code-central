// Package copilot is the Copilot CLI Harness: it runs a Turn as copilot
// -p and reads how it ended from the JSON events copilot prints.
package copilot

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/factory/harness"
)

// Options are what every Turn of copilot is run with.
type Options struct {
	// Path is the copilot to run.
	Path    string
	Environ []string
	Stderr  io.Writer
	// Clock times Session Events; nil is the system clock.
	Clock clock.Clock
	// Bypass runs Turns with every tool allowed.
	Bypass bool
	// Args are the Harness Args, passed after the Factory's own flags.
	Args []string
	// MCPConfig is the Code Central MCP server as copilot is given it:
	// copilot skips the workspace's .mcp.json in a folder it hasn't been
	// told to trust.
	MCPConfig string
	// InstructionsRoot is the Factory's own folder that holds each
	// session's instructions, outside every repository.
	InstructionsRoot string
}

// Harness runs Turns of copilot.
type Harness struct {
	o Options
}

var _ harness.Harness = (*Harness)(nil)

// New is the Harness of copilot as o says.
func New(o Options) *Harness {
	if o.Clock == nil {
		o.Clock = clock.System{}
	}
	return &Harness{o: o}
}

// Name is copilot.
func (*Harness) Name() string { return "copilot" }

// DisplayName is Copilot CLI.
func (*Harness) DisplayName() string { return "Copilot CLI" }

// MCPConfig is .mcp.json: the base must still hold it for the human's
// own sessions, though copilot's Turns reach Code Central through
// Options.MCPConfig.
func (*Harness) MCPConfig() string { return ".mcp.json" }

// Capabilities: none is confirmed for copilot yet.
func (*Harness) Capabilities() harness.Capabilities { return harness.Capabilities{} }

// Denials is nil: copilot's Turns end in no denial Round.
func (*Harness) Denials() harness.DenialRules { return nil }

// Discover finds out nothing yet: any effort and model are passed on.
func (*Harness) Discover(string, func(string, ...any)) harness.Accepts { return harness.Accepts{} }

// VerifyArgs checks nothing yet: copilot reports a flag it doesn't
// accept when the first Turn runs.
func (*Harness) VerifyArgs(string, func(string, ...any)) error { return nil }

// Run runs t as copilot -p, with its system prompt written as the
// session's instructions first.
func (h *Harness) Run(ctx context.Context, t harness.Turn) harness.Outcome {
	t = t.WithDefaults()
	dir := filepath.Join(h.o.InstructionsRoot, t.Session)
	if err := writeInstructions(dir, t.SystemPrompt); err != nil {
		t.Linef("can't write copilot's instructions: %v", err)
		return harness.Outcome{Kind: harness.Failed, StartErr: err}
	}
	usagePath := filepath.Join(dir, usageFileName)
	if err := os.Remove(usagePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Linef("can't clear copilot's usage file: %v", err)
	}
	t.BeforeStart()
	cmd := exec.Command(h.o.Path, h.args(t, usagePath)...)
	cmd.Dir = t.Dir
	cmd.Env = h.environ(dir)
	stderr := &headWriter{limit: maxStderr}
	cmd.Stderr = stderr
	if h.o.Stderr != nil {
		cmd.Stderr = io.MultiWriter(h.o.Stderr, stderr)
	}
	var ended end
	exit, err := t.Exec(ctx, cmd, func(stdout io.Reader) {
		ended = readStream(stdout, t, h.o.Clock.Now)
	})
	if err != nil {
		t.Linef("can't start copilot: %v", err)
		return harness.Outcome{Kind: harness.Failed, StartErr: err}
	}
	ended.exit = exit
	ended.stderr = stderr.String()
	postUsage(usagePath, t, h.o.Clock.Now())
	return ended.outcome(ctx.Err() != nil)
}

// args are copilot's args for t: the prompt in JSON, the session to
// start or resume, the Turn's model, effort, folders and allowed tools,
// the Code Central MCP server, the file for its token usage, then the
// Harness Args.
func (h *Harness) args(t harness.Turn, usagePath string) []string {
	args := []string{"-p", t.Prompt, "--output-format", "json"}
	if t.Resume {
		args = append(args, "--resume="+t.Session)
	} else {
		args = append(args, "--session-id", t.Session)
	}
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.Effort != "" {
		args = append(args, "--reasoning-effort", t.Effort)
	}
	for _, d := range t.AddDirs {
		args = append(args, "--add-dir", d)
	}
	for _, rule := range append([]string{client.ServerName}, t.AllowedTools...) {
		args = append(args, "--allow-tool", rule)
	}
	if h.o.Bypass {
		args = append(args, "--allow-all")
	}
	args = append(args, "--additional-mcp-config", h.o.MCPConfig, "--usage-output-file", usagePath)
	return append(args, h.o.Args...)
}

// environ is the Factory's environment for a Turn whose instructions are
// in dir: without the session claude runs the Factory in, which isn't
// the Turn's, and with the repository's hooks run under -p.
func (h *Harness) environ(dir string) []string {
	var env []string
	for _, kv := range h.o.Environ {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "CLAUDE_CODE_SESSION_ID", "GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS", "COPILOT_CUSTOM_INSTRUCTIONS_DIRS":
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true", "COPILOT_CUSTOM_INSTRUCTIONS_DIRS="+dir)
}
