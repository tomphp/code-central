package harness_test

import (
	"testing"

	"github.com/tomoram/code-central/factory/harness"
)

func TestReservedFlagsRefuseAHarnessArgTheFactorySets(t *testing.T) {
	t.Parallel()
	reserved := harness.ReservedFlags{"--model": "use the Factory's --model", "-p": ""}
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"none":            {nil, ""},
		"free":            {[]string{"--no-color", "--verbose=2"}, ""},
		"with a hint":     {[]string{"--no-color", "--model", "x"}, "--model can't be a Harness Arg: use the Factory's --model"},
		"in = form":       {[]string{"--model=x"}, "--model=x can't be a Harness Arg: use the Factory's --model"},
		"without a hint":  {[]string{"-p"}, "-p can't be a Harness Arg: the Factory sets -p itself"},
		"a bare --":       {[]string{"--", "-p"}, "a -- among the Harness Args: it ends the flags"},
		"a value like it": {[]string{"--modelx"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := reserved.Check(tc.args, "it ends the flags")
			if got := errString(err); got != tc.want {
				t.Errorf("Check(%q) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
