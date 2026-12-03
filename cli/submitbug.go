package cli

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// Reporting a Bug.
func init() {
	commands["submit-bug"] = handWritten(ops.SubmitBug, "submit-bug [--text <md> | --file <path|->] [--draft] [--full]  report a Bug; its first line becomes the Ticket's title", runSubmitBug)
}

func runSubmitBug(ctx context.Context, e Env, args []string) error {
	fs := flagSet("submit-bug")
	project := addScope(fs)
	inline := fs.String("text", "", "")
	file := fs.String("file", "", "")
	draft := fs.Bool("draft", false, "")
	full := fs.Bool("full", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usagef("unexpected argument %q", pos[0])
	}
	sc, err := resolveScope(e, *project)
	if err != nil {
		return err
	}
	text, err := longInput(e, *inline, *file)
	if err != nil {
		return err
	}
	v, err := sc.client.SubmitBug(ctx, sc.project, api.SubmitBugInput{Text: text, Draft: *draft, Full: *full})
	if err != nil {
		return err
	}
	return printJSON(e, v)
}
