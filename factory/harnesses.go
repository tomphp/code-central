package factory

import (
	"slices"
	"strings"

	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/claude"
	"github.com/tomoram/code-central/factory/harness/copilot"
)

// defaultHarness is what --harness is when it isn't given.
const defaultHarness = "claude"

// harnessBuilder checks a Harness's args, finds its program and builds
// the Harness around it for the Project.
type harnessBuilder struct {
	checkArgs func(args []string) error
	locate    func(lookPath func(name string) (string, bool)) (string, error)
	build     func(program string, e Env, o options, project string) (harness.Harness, error)
}

// harnessBuilders are the Harnesses --harness accepts, by name.
var harnessBuilders = map[string]harnessBuilder{
	"claude": {
		checkArgs: claude.New(claude.Options{}).CheckArgs,
		locate:    claude.Locate,
		build: func(program string, e Env, o options, _ string) (harness.Harness, error) {
			return claude.New(claude.Options{
				Path: program, Environ: e.Environ, Stderr: e.Stderr, Clock: e.Clock,
				Bypass: o.bypass, Args: o.harnessArgs,
			}), nil
		},
	},
	"copilot": {
		checkArgs: copilot.New(copilot.Options{}).CheckArgs,
		locate:    copilot.Locate,
		build: func(program string, e Env, o options, project string) (harness.Harness, error) {
			root, err := e.home().State("code-central-factory", "copilot", project)
			if err != nil {
				return nil, err
			}
			return copilot.New(copilot.Options{
				Path: program, Environ: e.Environ, Stderr: e.Stderr, Clock: e.Clock,
				Bypass: o.bypass, Args: o.harnessArgs,
				MCPConfig: client.MCPConfig(project, e.getenv), InstructionsRoot: root,
			}), nil
		},
	},
}

// harnessNames lists the accepted --harness values, sorted.
func harnessNames() string {
	names := make([]string, 0, len(harnessBuilders))
	for name := range harnessBuilders {
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// checkHarnessArgs asks the Harness name stands for whether it takes
// args, before any program is located.
func checkHarnessArgs(name string, args []string) error {
	return harnessBuilders[name].checkArgs(args)
}

// newHarness locates the program of o's Harness and builds the Harness
// for project.
func newHarness(e Env, o options, project string) (harness.Harness, error) {
	b := harnessBuilders[o.harness]
	program, err := b.locate(e.lookPath)
	if err != nil {
		return nil, err
	}
	return b.build(program, e, o, project)
}
