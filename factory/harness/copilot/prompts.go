package copilot

import (
	"fmt"
	"strings"

	"github.com/tomoram/code-central/factory/harness"
)

// SkillPrompt is the skill as a slash command, which copilot runs under
// -p (docs/research/copilot-cli.md, fact 3).
func (*Harness) SkillPrompt(skill, args string) string {
	return fmt.Sprintf("/%s %s", skill, args)
}

// ToolLoadingNote is empty: copilot finds its deferred tools itself
// (docs/research/copilot-cli.md, fact 8).
func (*Harness) ToolLoadingNote() string { return "" }

// LoginCommand is copilot's /login command, which its own login error
// names.
func (*Harness) LoginCommand() string {
	return "`/login` in `copilot`, or set `COPILOT_GITHUB_TOKEN` to a fine-grained token"
}

// ResumeCommand is copilot --resume=session, with the --add-dir flags
// that give a Turn its other Repositories' worktrees, and the MCP config
// code-central copilot-mcp prints, since a hand-run reaches Code Central
// the way a Turn does.
func (*Harness) ResumeCommand(session string, addDirs []string) string {
	var b strings.Builder
	b.WriteString("copilot --resume=" + session)
	for _, d := range addDirs {
		b.WriteString(" --add-dir " + harness.JoinArgs([]string{d}))
	}
	b.WriteString(` --additional-mcp-config "$(code-central copilot-mcp)"`)
	return b.String()
}
