// Command testbase answers "does this test fail on the base?" without
// touching the stash or the working tree:
//
//	go run ./internal/testbase [-base main] [-run <Go test>] [<file>]
//
// It adds a detached worktree at the merge-base of HEAD and the base under
// the temporary folder, runs the same check there, and always removes the
// worktree. The check follows the file: a web e2e file runs `make e2e F=`,
// another web file `make vitest F=`, a Go file `go test` on its package
// (narrowed by -run), and no file the whole `make test`. Its exit status is
// the check's.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
)

func main() {
	base := flag.String("base", "main", "the branch the work lands in")
	goRun := flag.String("run", "", "a Go test name to run, with a Go file")
	flag.Parse()
	check, err := checkFor(flag.Arg(0), *goRun)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testbase:", err)
		os.Exit(2)
	}
	os.Exit(run(*base, check))
}

func checkFor(file, goRun string) ([]string, error) {
	file = strings.ReplaceAll(file, "\\", "/")
	switch {
	case file == "":
		return []string{"make", "test"}, nil
	case strings.HasPrefix(file, "web/src/e2e/"):
		return []string{"make", "e2e", "F=" + file}, nil
	case strings.HasPrefix(file, "web/"):
		return []string{"make", "vitest", "F=" + file}, nil
	case strings.HasSuffix(file, ".go"):
		check := []string{"go", "test", "-count=1", "./" + path.Dir(file)}
		if goRun != "" {
			check = append(check, "-run", goRun)
		}
		return check, nil
	}
	return nil, fmt.Errorf("don't know how to run %q on the base: give a web or Go file, or none for make test", file)
}

func run(base string, check []string) int {
	mergeBase, err := output("git", "merge-base", "HEAD", base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testbase:", err)
		return 1
	}
	dir, err := os.MkdirTemp("", "code-central-test-base-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testbase:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	if _, err := output("git", "worktree", "add", "--detach", dir, mergeBase); err != nil {
		fmt.Fprintln(os.Stderr, "testbase:", err)
		return 1
	}
	defer exec.Command("git", "worktree", "remove", "--force", dir).Run()

	fmt.Printf("on the base at %s: %s\n", mergeBase[:12], strings.Join(check, " "))
	cmd := exec.Command(check[0], check[1:]...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("FAILS on the base")
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		return 1
	}
	fmt.Println("PASSES on the base")
	return 0
}

func output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
