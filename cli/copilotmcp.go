package cli

import (
	"context"
	"fmt"

	"github.com/tomoram/code-central/client"
)

func runCopilotMCP(_ context.Context, e Env, args []string) error {
	fs := flagSet("copilot-mcp")
	project := addScope(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usagef("unexpected argument %q", pos[0])
	}
	key, err := client.ResolveProject(e.Dir, *project, e.Getenv)
	if err != nil {
		return err
	}
	if key == "" {
		return usagef("no Project: pass --project <key>, set CODE_CENTRAL_PROJECT, or run `code-central init` in the repository")
	}
	_, err = fmt.Fprintln(e.Stdout, client.MCPConfig(key, e.Getenv))
	return err
}
