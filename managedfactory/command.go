// The Managed Factory's command line: code-central-factory's flags from
// its settings, and the command the service starts it with.
package managedfactory

import (
	"os/exec"
	"slices"
	"strings"

	"github.com/tomoram/code-central/domain"
)

// Args is the Managed Factory's command line after the program: --managed,
// each set option as its flag, then -- and the Harness Args when there
// are any.
func Args(s domain.ManagedFactorySettings) []string {
	args := []string{"--managed"}
	for _, o := range []struct{ flag, value string }{{"--harness", string(s.Harness)}, {"--model", s.Model}, {"--effort", s.Effort}} {
		if o.value != "" {
			args = append(args, o.flag, o.value)
		}
	}
	if s.BypassPermissions {
		args = append(args, "--bypass-permissions")
	}
	if s.NoChat {
		args = append(args, "--no-chat")
	}
	if s.Poll != 0 {
		args = append(args, "--poll", s.Poll.String())
	}
	if s.Verbose {
		args = append(args, "--verbose")
	}
	if len(s.HarnessArgs) > 0 {
		args = append(append(args, "--"), s.HarnessArgs...)
	}
	return args
}

// command is project's Managed Factory as a process: cfg.Program with
// Args, in the clone with the service's environment, CODE_CENTRAL_PROJECT
// naming the Project.
func (cfg Supervision) command(project string, s domain.ManagedFactorySettings) *exec.Cmd {
	cmd := exec.Command(cfg.Program, Args(s)...)
	cmd.Dir = s.Path
	cmd.Env = append(slices.Clone(cfg.Environ), "CODE_CENTRAL_PROJECT="+project)
	return cmd
}

// commandLine is cmd as the Factory Log shows it.
func commandLine(cmd *exec.Cmd) string { return strings.Join(cmd.Args, " ") }
