package factory

import (
	"slices"
	"strings"

	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/claude"
)

// defaultHarness is what --harness is when it isn't given.
const defaultHarness = "claude"

// harnessBuilder finds the program of a Harness and builds the Harness
// around it.
type harnessBuilder struct {
	locate func(lookPath func(name string) (string, bool)) (string, error)
	build  func(program string, e Env, o options) harness.Harness
}

// harnessBuilders are the Harnesses --harness accepts, by name.
var harnessBuilders = map[string]harnessBuilder{
	"claude": {
		locate: claude.Locate,
		build: func(program string, e Env, o options) harness.Harness {
			return claude.New(claude.Options{
				Path: program, Environ: e.Environ, Stderr: e.Stderr, Clock: e.Clock,
				Bypass: o.bypass, Args: o.harnessArgs,
			})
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
	return harnessBuilders[name].build("", Env{}, options{}).CheckArgs(args)
}

// newHarness locates the program of o's Harness and builds the Harness.
func newHarness(e Env, o options) (harness.Harness, error) {
	b := harnessBuilders[o.harness]
	program, err := b.locate(e.lookPath)
	if err != nil {
		return nil, err
	}
	return b.build(program, e, o), nil
}
