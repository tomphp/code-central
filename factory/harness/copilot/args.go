// Harness Args (Spec code-central-516): the Harness refuses the ones the
// Factory sets itself.

package copilot

import "github.com/tomoram/code-central/factory/harness"

var reservedFlags = harness.ReservedFlags{
	"--model":                 "use the Factory's --model",
	"--reasoning-effort":      "use the Factory's --effort",
	"--effort":                "use the Factory's --effort",
	"--allow-all":             "use --bypass-permissions",
	"--yolo":                  "use --bypass-permissions",
	"--allow-all-tools":       "use --bypass-permissions",
	"--allow-tool":            harness.UsePermissions,
	"--deny-tool":             harness.UsePermissions,
	"-p":                      "",
	"--prompt":                "",
	"--output-format":         "",
	"--session-id":            "",
	"--resume":                "",
	"--continue":              "",
	"--additional-mcp-config": "",
	"--add-dir":               "",
	"--usage-output-file":     "",
}

// CheckArgs refuses a Harness Arg the Factory sets itself, and a bare --.
func (*Harness) CheckArgs(args []string) error {
	return reservedFlags.Check(args, "copilot would take what follows as its prompt")
}
