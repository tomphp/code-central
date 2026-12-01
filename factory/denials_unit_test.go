package factory

import (
	"encoding/json"
	"testing"

	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/factory/harness/claude"
)

type noDenialList struct{ *claude.Harness }

func (noDenialList) Denials() harness.DenialRules { return nil }

func bash(command string) harness.Denial {
	return harness.Denial{Tool: "Bash", Input: json.RawMessage(`{"command":"` + command + `"}`)}
}

func TestAHarnessWithNoDenialListHasNoDenialsToAskAbout(t *testing.T) {
	out := harness.Outcome{Denials: []harness.Denial{bash("npm install")}}
	if calls := denialsOf(noDenialList{claude.New(claude.Options{})}, out, "/work"); len(calls) != 0 {
		t.Errorf("denied calls %v, want none", calls)
	}
}

func TestADeniedCallIsAskedAboutOnceWithThePermissionRuleThatAllowsIt(t *testing.T) {
	glob := harness.Denial{Tool: "Glob", Input: json.RawMessage(`{"pattern":"*.go"}`)}
	out := harness.Outcome{Denials: []harness.Denial{bash("npm install"), glob, bash("npm install")}}
	calls := denialsOf(claude.New(claude.Options{}), out, "/work")
	if len(calls) != 2 {
		t.Fatalf("denied calls %v, want the two distinct ones", calls)
	}
	if !calls[0].covered || calls[0].rule.String() != "shell(npm install)" {
		t.Errorf("the Bash call's rule is %v (%v), want shell(npm install)", calls[0].rule, calls[0].covered)
	}
	if calls[1].covered {
		t.Errorf("the Glob call has the rule %v, want none", calls[1].rule)
	}
}

func TestDistinctCallsWithOneRuleAreEachAskedAbout(t *testing.T) {
	edit := func(path string) harness.Denial {
		return harness.Denial{Tool: "Edit", Input: json.RawMessage(`{"file_path":"` + path + `"}`)}
	}
	out := harness.Outcome{Denials: []harness.Denial{edit("/etc/hosts"), edit("/home/x/.netrc")}}
	calls := denialsOf(claude.New(claude.Options{}), out, "/work")
	if len(calls) != 2 || calls[0].rule.String() != "write" || calls[1].rule.String() != "write" {
		t.Errorf("denied calls %v, want both calls with the rule write", calls)
	}
}
