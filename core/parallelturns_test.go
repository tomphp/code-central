package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
)

// Parallel Turns (Spec code-central-1319): the Project's setting, the
// human's alone, read by the Factory on every poll.

func (f fixture) setParallelTurns(n int) error {
	_, err := f.core.SetParallelTurns(human, "acme", api.SetParallelTurnsInput{ParallelTurns: n})
	return err
}

func TestAProjectReadsThreeParallelTurnsUntilTheHumanSetsThem(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if got := f.projectView(t, "acme").ParallelTurns; got != 3 {
		t.Fatalf("parallel_turns = %d, want 3", got)
	}
	v, err := f.core.SetParallelTurns(human, "acme", api.SetParallelTurnsInput{ParallelTurns: 7, Full: true})
	if err != nil || v.Record.ParallelTurns != 7 {
		t.Fatalf("set_parallel_turns returned %+v, %v, want 7", v, err)
	}
	if got := f.projectView(t, "acme").ParallelTurns; got != 7 {
		t.Fatalf("parallel_turns = %d, want 7", got)
	}
}

func TestParallelTurnsAcceptsOneToTwentyAndRefusesOthersOnItsField(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	for _, n := range []int{1, 20} {
		if err := f.setParallelTurns(n); err != nil {
			t.Fatalf("%d: %v, want accepted", n, err)
		}
	}
	for _, n := range []int{0, 21} {
		var e *api.Error
		if err := f.setParallelTurns(n); !errors.As(err, &e) || e.Code != api.Invalid || e.Field != "parallel_turns" || !strings.Contains(e.Fix, "1 to 20") {
			t.Fatalf("%d: %v, want invalid on parallel_turns with a fix naming 1 to 20", n, err)
		}
	}
	if got := f.projectView(t, "acme").ParallelTurns; got != 20 {
		t.Fatalf("parallel_turns = %d, want 20 kept after the refusals", got)
	}
}

func TestParallelTurnsIsTheHumansAlone(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	for _, actor := range []api.Actor{api.Agent, api.Integration} {
		_, err := f.core.SetParallelTurns(api.WithActor(ctx, actor), "acme", api.SetParallelTurnsInput{ParallelTurns: 5})
		var e *api.Error
		if !errors.As(err, &e) || e.Code != api.ActionNotAllowed {
			t.Fatalf("as %s: %v, want action_not_allowed", actor, err)
		}
	}
}

func TestSavingTheSameParallelTurnsDoesNotWakeTheFactory(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.setParallelTurns(5); err != nil {
		t.Fatal(err)
	}
	if f.wakes(t, func(f fixture) error { return f.setParallelTurns(5) }) {
		t.Fatal("next_factory_wake woken, want empty")
	}
}
