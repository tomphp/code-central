package store_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

func TestTheRealChainMigratesAFormat61StoreToThePermissionsFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 61\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if p.Permissions != nil || !p.PermissionsOrDefault().Equal(domain.DefaultPermissions()) {
			t.Errorf("Permissions = %+v, want unset reading the defaults", p.Permissions)
		}
		return nil
	})
}

func TestAProjectKeepsItsPermissionsAcrossAReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 62\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\npermissions:\n  allow: [write, shell(make:*)]\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if p.Permissions == nil || !slices.Equal(domain.RuleTexts(p.Permissions.Allow), []string{"write", "shell(make:*)"}) || len(p.Permissions.Deny) != 0 {
			t.Errorf("Permissions = %+v, want allow write and shell(make:*), deny nothing", p.Permissions)
		}
		return nil
	})
}

func TestAProjectKeepsEmptyPermissionsApartFromTheDefaults(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 62\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\npermissions: {}\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if p.Permissions == nil || len(p.Permissions.Allow)+len(p.Permissions.Deny) != 0 {
			t.Errorf("Permissions = %+v, want saved and empty", p.Permissions)
		}
		return nil
	})
}

func TestAStoredPermissionRuleThatDoesNotParseFailsTheLoadNamingIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 62\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\npermissions:\n  deny: [edit]\n")

	_, err := store.Open(dir)
	if err == nil || !strings.Contains(err.Error(), "permissions.deny[0]") || !strings.Contains(err.Error(), `"edit"`) {
		t.Fatalf("%v, want refused naming permissions.deny[0] and edit", err)
	}
}
