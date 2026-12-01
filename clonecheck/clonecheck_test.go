package clonecheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomoram/code-central/clonecheck"
)

const acmeMCP = `{"mcpServers":{"code-central":{"type":"http","url":"http://localhost:7733/p/acme/mcp"}}}`

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func clone(t *testing.T, mcp string, commit bool) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(mcp), 0o644); err != nil {
		t.Fatal(err)
	}
	if commit {
		git(t, dir, "add", ".mcp.json")
		git(t, dir, "commit", "-q", "-m", "init")
	}
	return dir
}

func wantRefused(t *testing.T, err error, why string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), why) {
		t.Fatalf("err = %v, want it to say %q", err, why)
	}
}

func TestACloneWhoseCommittedMCPFileNamesTheProjectPasses(t *testing.T) {
	if err := clonecheck.Check(clone(t, acmeMCP, true), "acme"); err != nil {
		t.Fatal(err)
	}
}

func TestAPathThatIsNoCloneIsRefused(t *testing.T) {
	wantRefused(t, clonecheck.Check(t.TempDir(), "acme"), "isn't a git clone")
	wantRefused(t, clonecheck.Check(filepath.Join(t.TempDir(), "missing"), "acme"), "isn't a git clone")
}

func TestACloneWithoutACommittedMCPFileIsRefused(t *testing.T) {
	wantRefused(t, clonecheck.Check(clone(t, acmeMCP, false), "acme"), "has no committed .mcp.json")
}

func TestACloneOfAnotherProjectIsRefused(t *testing.T) {
	other := strings.Replace(acmeMCP, "/p/acme/", "/p/web/", 1)
	wantRefused(t, clonecheck.Check(clone(t, other, true), "acme"), `names Project "web", not "acme"`)
	wantRefused(t, clonecheck.Check(clone(t, `{}`, true), "acme"), "names no Project")
	wantRefused(t, clonecheck.Check(clone(t, `nope`, true), "acme"), "isn't valid JSON")
}
