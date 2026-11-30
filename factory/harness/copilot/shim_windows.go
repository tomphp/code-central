package copilot

import (
	"fmt"
	"path/filepath"
	"strings"
)

// refuseShim refuses a copilot that isn't a native copilot.exe, such as
// the npm shim copilot.cmd: Go runs a .cmd or .bat through cmd.exe, which
// cuts arguments at a newline and expands %...%, so a multi-line prompt
// wouldn't arrive intact.
func refuseShim(path string) error {
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil
	}
	return fmt.Errorf("copilot on PATH is %s, not a native copilot.exe: %s, like the npm shim copilot.cmd, can't carry a multi-line prompt, because Windows runs it through cmd.exe, which cuts arguments at a newline. "+
		"Install the native copilot.exe with `winget install GitHub.Copilot`, put it before the npm folder on PATH, and start the Factory again", path, filepath.Base(path))
}
