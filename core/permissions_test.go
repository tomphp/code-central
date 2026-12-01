package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
)

// Permissions (Spec code-central-1357): the Project's Permission Rules,
// set whole by the human and added to one allow rule at a time by the
// Factory.

var defaultAllow, defaultDeny = []string{"write", "read", "shell(git:*)"}, []string{"shell(git push:*)"}

func (f fixture) setPermissions(in api.SetPermissionsInput) error {
	_, err := f.core.SetPermissions(human, "acme", in)
	return err
}

func (f fixture) allowPermissionRule(rule string) error {
	_, err := f.core.AllowPermissionRule(ctx, "acme", api.AllowPermissionRuleInput{Rule: rule})
	return err
}

func assertPermissions(t *testing.T, got api.PermissionsView, allow, deny []string, defaults bool) {
	t.Helper()
	if !slices.Equal(got.Allow, allow) || !slices.Equal(got.Deny, deny) || got.Defaults != defaults {
		t.Fatalf("permissions = %+v, want allow %v deny %v defaults %v", got, allow, deny, defaults)
	}
}

func TestAProjectReadsTheDefaultPermissionsUntilTheHumanSavesThem(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	assertPermissions(t, f.projectView(t, "acme").Permissions, defaultAllow, defaultDeny, true)
}

func TestSetPermissionsStoresBothListsWhole(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	v, err := f.core.SetPermissions(human, "acme", api.SetPermissionsInput{Allow: []string{"write(src/**)", "shell(make test)", "write(src/**)"}, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	assertPermissions(t, v.Record.Permissions, []string{"write(src/**)", "shell(make test)"}, []string{}, false)
	assertPermissions(t, f.projectView(t, "acme").Permissions, []string{"write(src/**)", "shell(make test)"}, []string{}, false)
}

func TestSetPermissionsRefusesTheFirstBadRuleByNameAndKeepsWhatWasSaved(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	err := f.setPermissions(api.SetPermissionsInput{Allow: []string{"write"}, Deny: []string{"url", "write(/etc)", "nope"}})
	var e *api.Error
	if !errors.As(err, &e) || e.Code != api.Invalid || e.Field != "deny" || !strings.Contains(e.Message, `"write(/etc)"`) || !strings.Contains(e.Message, "absolute") {
		t.Fatalf("%v, want invalid on deny naming write(/etc) as absolute", err)
	}
	assertPermissions(t, f.projectView(t, "acme").Permissions, defaultAllow, defaultDeny, true)
}

func TestUseDefaultsClearsTheSavedPermissions(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.setPermissions(api.SetPermissionsInput{Allow: []string{"read"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.setPermissions(api.SetPermissionsInput{UseDefaults: true}); err != nil {
		t.Fatal(err)
	}
	assertPermissions(t, f.projectView(t, "acme").Permissions, defaultAllow, defaultDeny, true)
}

func TestGoingBackToTheDefaultsWakesTheFactory(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.setPermissions(api.SetPermissionsInput{Allow: []string{"read"}}); err != nil {
		t.Fatal(err)
	}
	if !f.wakes(t, func(f fixture) error { return f.setPermissions(api.SetPermissionsInput{UseDefaults: true}) }) {
		t.Fatal("next_factory_wake ended empty, want woken")
	}
}

func TestUseDefaultsTakesNoRules(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	var e *api.Error
	if err := f.setPermissions(api.SetPermissionsInput{UseDefaults: true, Deny: []string{"url"}}); !errors.As(err, &e) || e.Code != api.Invalid || e.Field != "use_defaults" {
		t.Fatalf("%v, want invalid on use_defaults", err)
	}
}

func TestSetPermissionsIsTheHumansAlone(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	for _, actor := range []api.Actor{api.Agent, api.Integration} {
		_, err := f.core.SetPermissions(api.WithActor(ctx, actor), "acme", api.SetPermissionsInput{Allow: []string{"read"}})
		var e *api.Error
		if !errors.As(err, &e) || e.Code != api.ActionNotAllowed {
			t.Fatalf("as %s: %v, want action_not_allowed", actor, err)
		}
	}
}

func TestAllowingARuleOnAProjectWithNoneSavedStoresTheDefaultsAndTheRule(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.allowPermissionRule(" url(go.dev) "); err != nil {
		t.Fatal(err)
	}
	assertPermissions(t, f.projectView(t, "acme").Permissions, append(slices.Clone(defaultAllow), "url(go.dev)"), defaultDeny, false)
}

func TestAllowingARuleAlreadyInTheAllowListChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	if err := f.setPermissions(api.SetPermissionsInput{Allow: []string{"read"}}); err != nil {
		t.Fatal(err)
	}
	w, err := f.core.AllowPermissionRule(ctx, "acme", api.AllowPermissionRuleInput{Rule: "read"})
	if err != nil || len(w.Changed) != 0 {
		t.Fatalf("%+v, %v, want an Acknowledgement changing nothing", w, err)
	}
	if f.wakes(t, func(f fixture) error { return f.allowPermissionRule("read") }) {
		t.Fatal("next_factory_wake woken, want empty")
	}
	assertPermissions(t, f.projectView(t, "acme").Permissions, []string{"read"}, []string{}, false)
}

func TestAllowingARuleRefusesOneThatDoesNotParse(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	var e *api.Error
	if err := f.allowPermissionRule("edit(src)"); !errors.As(err, &e) || e.Code != api.Invalid || e.Field != "rule" || !strings.Contains(e.Message, `"edit(src)"`) {
		t.Fatalf("%v, want invalid on rule naming edit(src)", err)
	}
}

func TestSavingTheSamePermissionsDoesNotWakeTheFactory(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	same := api.SetPermissionsInput{Allow: []string{"read"}}
	if err := f.setPermissions(same); err != nil {
		t.Fatal(err)
	}
	if f.wakes(t, func(f fixture) error { return f.setPermissions(same) }) {
		t.Fatal("next_factory_wake woken, want empty")
	}
}
