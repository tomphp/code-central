// Harness Args (Spec code-central-516): what follows -- on the Factory's
// command line is flags of copilot the Factory passes, as given, to
// every Turn. The Harness refuses the ones the Factory sets itself.

package copilot

import (
	"errors"
	"fmt"
	"strings"
)

// reservedFlags maps each flag the Factory sets itself to what to say
// about it; "" is "the Factory sets <flag> itself".
var reservedFlags = map[string]string{
	"--model":                 "use the Factory's --model",
	"--reasoning-effort":      "use the Factory's --effort",
	"--effort":                "use the Factory's --effort",
	"--allow-all":             "use --bypass-permissions",
	"--yolo":                  "use --bypass-permissions",
	"--allow-all-tools":       "use --bypass-permissions",
	"--allow-tool":            "",
	"-p":                      "",
	"--prompt":                "",
	"--output-format":         "",
	"--session-id":            "",
	"--resume":                "",
	"--continue":              "",
	"--additional-mcp-config": "",
	"--add-dir":               "",
}

// CheckArgs refuses a Harness Arg the Factory sets itself, in its
// --flag or --flag=value form, and a bare --.
func (*Harness) CheckArgs(args []string) error {
	for _, a := range args {
		if a == "--" {
			return errors.New("a -- among the Harness Args: copilot would take what follows as its prompt")
		}
		name, _, _ := strings.Cut(a, "=")
		hint, reserved := reservedFlags[name]
		if !reserved {
			continue
		}
		if hint == "" {
			hint = "the Factory sets " + name + " itself"
		}
		return fmt.Errorf("%s can't be a Harness Arg: %s", a, hint)
	}
	return nil
}
