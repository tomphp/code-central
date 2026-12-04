package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckFollowsTheFile(t *testing.T) {
	for _, c := range []struct {
		file, goRun string
		want        []string
	}{
		{"", "", []string{"make", "test"}},
		{"web/src/e2e/phone.spec.ts", "", []string{"make", "e2e", "F=web/src/e2e/phone.spec.ts"}},
		{"web/src/Inbox.test.tsx", "", []string{"make", "vitest", "F=web/src/Inbox.test.tsx"}},
		{"factory/run_test.go", "", []string{"go", "test", "-count=1", "./factory"}},
		{"factory/run_test.go", "TestX", []string{"go", "test", "-count=1", "./factory", "-run", "TestX"}},
		{"web\\src\\a.test.ts", "", []string{"make", "vitest", "F=web/src/a.test.ts"}},
	} {
		got, err := checkFor(c.file, c.goRun)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("checkFor(%q, %q) = %v, %v; want %v", c.file, c.goRun, got, err, c.want)
		}
	}
	if _, err := checkFor("README.md", ""); err == nil {
		t.Error("a file with no check should be refused")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestRunsOnTheMergeBaseAndRemovesTheWorktree(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	os.WriteFile(filepath.Join(repo, "marker"), []byte("base"), 0o644)
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "base")
	git(t, repo, "switch", "-c", "work")
	os.WriteFile(filepath.Join(repo, "marker"), []byte("work"), 0o644)
	git(t, repo, "commit", "-am", "work")
	t.Chdir(repo)

	if code := run("main", []string{"git", "grep", "-q", "base", "marker"}); code != 0 {
		t.Errorf("the check should see the base's files, exit %d", code)
	}
	if code := run("main", []string{"git", "grep", "-q", "work", "marker"}); code != 1 {
		t.Errorf("exit = %d, want the check's 1", code)
	}
	if got := git(t, repo, "worktree", "list"); strings.Count(got, "\n") != 0 {
		t.Errorf("worktrees left behind:\n%s", got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("working tree touched:\n%s", got)
	}
}
