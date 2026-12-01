// Harness Args (Spec code-central-516): what follows -- on the Factory's
// command line is flags the Factory passes, as given, to every Turn.

package harness

import (
	"errors"
	"fmt"
	"strings"
)

// ReservedFlags maps each flag the Factory sets itself to what to say
// about it; "" is "the Factory sets <flag> itself".
type ReservedFlags map[string]string

// UsePermissions is what to say about a flag the Factory sets from the
// Project's Permissions.
const UsePermissions = "set Permissions in Project Options"

// Check refuses a Harness Arg the Factory sets itself, in its --flag or
// --flag=value form, and a bare --, saying why it refuses that.
func (r ReservedFlags) Check(args []string, dashDash string) error {
	for _, a := range args {
		if a == "--" {
			return errors.New("a -- among the Harness Args: " + dashDash)
		}
		name, _, _ := strings.Cut(a, "=")
		hint, reserved := r[name]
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
