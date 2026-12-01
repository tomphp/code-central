package factory_test

import (
	"github.com/tomoram/code-central/domain"
	"strings"
	"testing"

	"github.com/tomoram/code-central/factory/factorytest"
)

// hasInOrder checks that c has want in a row after the Factory's flags,
// and ends with -- and the prompt.
func hasInOrder(t *testing.T, c factorytest.Call, want ...string) {
	t.Helper()
	got := strings.Join(c.Args, "\x00")
	if !strings.Contains(got, strings.Join(want, "\x00")) {
		t.Errorf("args %q don't have %q in a row", c.Args, want)
	}
	n := len(c.Args)
	if n < 2 || c.Args[n-2] != "--" || c.Args[n-1] != c.Prompt {
		t.Errorf("args %q don't end with -- and the prompt", c.Args)
	}
	if i := strings.Index(got, want[0]); i < strings.Index(got, "--output-format") {
		t.Errorf("args %q put the Harness Args before the Factory's flags", c.Args)
	}
}

func TestHarnessArgsReachEveryStartAndResumeBeforeThePrompt(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id, first, r := answeredTicket(t, h, "--", "--chrome", "--add-dir", "a", "b")
	r.Poll()
	h.WantState(id, domain.InReview)
	calls := h.Calls()
	if len(calls) != 2 {
		t.Fatalf("%d calls, want a start and a resume", len(calls))
	}
	hasInOrder(t, first, "--chrome", "--add-dir", "a", "b")
	hasInOrder(t, calls[1], "--chrome", "--add-dir", "a", "b")
	if !calls[1].Has("--resume") {
		t.Errorf("second call %q isn't a resume", calls[1].Args)
	}
}

func TestTheFactoryRefusesHarnessArgsItSetsItself(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	for _, tc := range [][]string{
		{"--model", "use the Factory's --model"},
		{"--resume", "the Factory sets --resume itself"},
		{"--", "ends the flags itself"},
	} {
		refuses(t, h, h.Repo, tc[1], "--", "--chrome", tc[0])
	}
	refuses(t, h, h.Repo, `unexpected argument "stray"`, "stray")
}

func TestTheFactoryRefusesToStartWhenClaudeNamesAHarnessArgUnknown(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.ClaudeRejects("--chrom")
	refuses(t, h, h.Repo, "error: unknown option '--chrom'", "--", "--chrom")
}

func TestTheFactoryWarnsAndCarriesOnWhenTheHarnessArgsCheckIsNotUnderstood(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.ClaudeSays("something new")
	id := h.ReadyTicket("Work")
	r := h.Start("--", "--chrome")
	h.WantState(id, domain.InReview)
	if out := r.Stderr() + r.Stdout(); !strings.Contains(out, "can't tell whether claude accepts the Harness Args") || !strings.Contains(out, "something new") {
		t.Errorf("no warning with claude's output:\n%s", out)
	}
}

func TestTheHarnessArgsCheckIsNotATurnAndOnlyRunsWithHarnessArgs(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.ClaudeSays("would warn")
	id := h.ReadyTicket("Work")
	r := h.Start()
	h.WantState(id, domain.InReview)
	if strings.Contains(r.Stderr()+r.Stdout(), "Harness Args") {
		t.Errorf("a Factory with no Harness Args mentioned them:\n%s%s", r.Stderr(), r.Stdout())
	}
	if n := len(h.Calls()); n != 1 {
		t.Errorf("%d calls, want only the turn", n)
	}
}

func TestTheFactoryPrintsTheHarnessArgsItPasses(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start("--", "--chrome", "--append-dir=x", "--add-dir", "my dir")
	r.WantOutput(`passing to every claude turn: --chrome --append-dir=x --add-dir "my dir"`)
}

func TestAFailureReportForATurnWithNoResultListsTheHarnessArgs(t *testing.T) {
	t.Parallel()
	for _, withArgs := range []bool{true, false} {
		h := factorytest.New(t, factorytest.FakeGit())
		id := h.ReadyTicket("Rejected")
		h.Script(id, factorytest.Exit(1))
		var args []string
		if withArgs {
			args = []string{"--", "--chrome"}
		}
		h.Start(args...)
		fr := h.WantState(id, domain.Failed).FailureReports[0]
		if got := strings.Contains(fr.WhatToFix, "--chrome"); got != withArgs {
			t.Errorf("with Harness Args %v, what-to-fix is %q", withArgs, fr.WhatToFix)
		}
	}
}
