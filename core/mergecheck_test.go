package core_test

import (
	"errors"
	"testing"

	"github.com/tomoram/code-central/api"
)

// The Merge Check (code-central-1469): the Project's setting, the human's
// alone, off until set, read by the Factory on every poll.

func (f fixture) setMergeCheck(on bool) error {
	_, err := f.core.SetMergeCheck(human, "acme", api.SetMergeCheckInput{On: on})
	return err
}

func TestAProjectsMergeCheckIsOffUntilTheHumanTurnsItOn(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if f.projectView(t, "acme").MergeCheck {
		t.Fatal("merge_check is on, want off")
	}
	if err := f.setMergeCheck(true); err != nil {
		t.Fatal(err)
	}
	if !f.projectView(t, "acme").MergeCheck {
		t.Fatal("merge_check is off, want on")
	}
	if err := f.setMergeCheck(false); err != nil || f.projectView(t, "acme").MergeCheck {
		t.Fatalf("turning it off left merge_check on, err %v", err)
	}
}

func TestMergeCheckIsTheHumansAlone(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	for _, actor := range []api.Actor{api.Agent, api.Integration} {
		_, err := f.core.SetMergeCheck(api.WithActor(ctx, actor), "acme", api.SetMergeCheckInput{On: true})
		var e *api.Error
		if !errors.As(err, &e) || e.Code != api.ActionNotAllowed {
			t.Fatalf("as %s: %v, want action_not_allowed", actor, err)
		}
	}
}

func TestSavingTheSameMergeCheckDoesNotWakeTheFactory(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.setMergeCheck(true); err != nil {
		t.Fatal(err)
	}
	if f.wakes(t, func(f fixture) error { return f.setMergeCheck(true) }) {
		t.Fatal("next_factory_wake woken, want empty")
	}
}
