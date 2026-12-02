//go:build e2e

package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/codecentraltest"
)

// managedStarted is serve's log line for acme's Managed Factory it
// started, with its pid.
var managedStarted = regexp.MustCompile(`started the Managed Factory for acme \(pid (\d+)\)`)

// managedWorld is a serve whose Managed Factory for acme runs the real
// code-central-factory in a scratch clone: the service's binary with the
// Factory's beside it, a home folder of its own for the Factory's state,
// and the fake claude on its path.
type managedWorld struct {
	svc   *service
	serve *process
	store string
	repo  string
	home  string
	env   []string
}

// startManagedWorld sets the world up, with the repository Project acme
// and init's files committed on main.
func startManagedWorld(t *testing.T) *managedWorld {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, home, shims := filepath.Join(root, "work", "acme"), filepath.Join(root, "home"), filepath.Join(root, "bin")
	for _, d := range []string{repo, home, shims} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := gitBinary(t)
	installSelf(t, filepath.Join(shims, "claude"+exeSuffix))
	w := &managedWorld{store: t.TempDir(), repo: repo, home: home, env: append(os.Environ(),
		"PATH="+shims+string(os.PathListSeparator)+filepath.Dir(git),
		"HOME="+home,
		fakeClaudeEnv+"="+bin,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=E2E", "GIT_AUTHOR_EMAIL=e2e@example.com",
		"GIT_COMMITTER_NAME=E2E", "GIT_COMMITTER_EMAIL=e2e@example.com",
	)}
	w.start(t, "127.0.0.1:0")

	w.git(t, "init", "-q", "-b", "main")
	if code, out := w.svc.cli(t, repo, "\n", "init", "--key", "acme"); code != 0 {
		t.Fatalf("init: exit %d: %s", code, out)
	}
	w.commit(t, "Set up Code Central")
	return w
}

// commit commits every change in the repository.
func (w *managedWorld) commit(t *testing.T, message string) {
	t.Helper()
	w.git(t, "add", "-A")
	w.git(t, "commit", "-q", "-m", message)
}

// start runs serve on the world's store, listening on listen, from a
// folder holding code-central-factory beside code-central.
func (w *managedWorld) start(t *testing.T, listen string) {
	t.Helper()
	p, msg := startServeIn(t, serveBesideFactory(t), w.store, listen, w.env)
	if p == nil {
		t.Fatalf("serve: %s", msg)
	}
	w.serve = p
	w.svc = &service{url: "http://" + p.addr, env: append(w.env, "CODE_CENTRAL_URL=http://"+p.addr, "CODE_CENTRAL_PROJECT=", "CLAUDE_CODE_SESSION_ID=")}
}

func (w *managedWorld) git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command(gitBinary(t), args...)
	cmd.Dir, cmd.Env = w.repo, w.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// serveBesideFactory is the code-central binary with code-central-factory
// in the same folder, where serve looks for it.
func serveBesideFactory(t *testing.T) string {
	t.Helper()
	if filepath.Dir(bin) == filepath.Dir(factoryBin) {
		return bin
	}
	dir := t.TempDir()
	for _, b := range []string{bin, factoryBin} {
		src, err := os.ReadFile(b)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(b)), src, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, filepath.Base(bin))
}

// setUp gives acme a Managed Factory on this host in the repository.
func (w *managedWorld) setUp(t *testing.T, autoStart bool) {
	t.Helper()
	host, _ := os.Hostname()
	body, _ := json.Marshal(map[string]any{"host": host, "path": w.repo, "poll_seconds": 5, "auto_start": autoStart})
	w.svc.human(t, "/api/p/acme/set_managed_factory", string(body))
}

// managedPID waits for serve's log to say it started acme's Managed
// Factory the n-th time and returns its pid.
func (w *managedWorld) managedPID(t *testing.T, n int) int {
	t.Helper()
	var pid int
	codecentraltest.Eventually(t, func() bool {
		m := managedStarted.FindAllStringSubmatch(w.serve.stderr.String(), -1)
		if len(m) < n {
			return false
		}
		pid, _ = strconv.Atoi(m[n-1][1])
		return true
	}, "serve didn't start the Managed Factory")
	if !alive(pid) {
		t.Fatalf("the Managed Factory %d isn't running:\n%s", pid, w.serve.stderr)
	}
	return pid
}

// starts is how many times serve's log says it started the Managed
// Factory.
func (w *managedWorld) starts() int {
	return len(managedStarted.FindAllString(w.serve.stderr.String(), -1))
}

// managedFactory reads acme's Managed Factory as the UI does.
func (w *managedWorld) managedFactory(t *testing.T) map[string]any {
	t.Helper()
	resp, err := http.Get(w.svc.url + "/api/projects/acme")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var p struct {
		ManagedFactory map[string]any `json:"managed_factory"`
	}
	json.NewDecoder(resp.Body).Decode(&p)
	return p.ManagedFactory
}

// status waits for acme's Managed Factory's status to be status.
func (w *managedWorld) status(t *testing.T, status string) {
	t.Helper()
	codecentraltest.Eventually(t, func() bool { return w.managedFactory(t)["status"] == status }, "the Managed Factory's status isn't %s", status)
}

// failedWith waits for acme's Managed Factory to be Failed with a reason
// holding want.
func (w *managedWorld) failedWith(t *testing.T, want string) {
	t.Helper()
	w.status(t, "failed")
	failure, _ := w.managedFactory(t)["failure"].(map[string]any)
	if reason, _ := failure["reason"].(string); !strings.Contains(reason, want) {
		t.Fatalf("the Managed Factory failed with %q, want %q in it:\n%s", reason, want, w.serve.stderr)
	}
}

// The service runs the Managed Factory, the real code-central-factory, in
// its clone as soon as it is set up with Auto start on, drains and force
// stops it on the human's marks, keeps a Stop across its own restart,
// starts it again on Start, and leaves no Factory behind when it is
// killed: the Factory exits when its stdin, a pipe from the service,
// closes.
func TestTheServiceSupervisesTheManagedFactory(t *testing.T) {
	w := startManagedWorld(t)
	w.setUp(t, true)

	// Auto start runs it in the clone, and its Heartbeat makes it Running.
	first := w.managedPID(t, 1)
	w.status(t, "running")
	if log := w.serve.stderr.String(); !strings.Contains(log, "acme: harness: claude") {
		t.Fatalf("the Factory's own lines aren't in the service's log:\n%s", log)
	}

	// Drain: with no turn running, it exits at once and is stopped.
	w.svc.human(t, "/api/p/acme/drain_managed_factory", `{}`)
	codecentraltest.Eventually(t, func() bool { return !alive(first) }, "the Managed Factory kept running after Drain")
	w.status(t, "stopped")

	// Start runs it again; Force stop stops it.
	w.svc.human(t, "/api/p/acme/start_managed_factory", `{}`)
	second := w.managedPID(t, 2)
	w.status(t, "running")
	w.svc.human(t, "/api/p/acme/force_stop_managed_factory", `{}`)
	codecentraltest.Eventually(t, func() bool { return !alive(second) }, "the Managed Factory kept running after Force stop")
	w.status(t, "stopped")

	// The Stop mark survives the service's restart: the Factory stays
	// stopped until Start, which runs it once.
	w.serve.stop(t)
	w.start(t, w.serve.addr)
	w.status(t, "stopped")
	w.svc.human(t, "/api/p/acme/start_managed_factory", `{}`)
	third := w.managedPID(t, 1)
	w.status(t, "running")
	if n := w.starts(); n != 1 {
		t.Fatalf("the restarted service started the Managed Factory %d times, want once on Start:\n%s", n, w.serve.stderr)
	}

	// Killed outright, the service leaves no Factory behind.
	if err := w.serve.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-w.serve.exited
	codecentraltest.Eventually(t, func() bool { return !alive(third) }, "the Managed Factory outlived the killed service")
}

// A Managed Factory that refuses to start is Failed with its reason, for
// the human, and isn't started again: a .mcp.json no longer committed on
// main, and a Factory the human started by hand in the same clone.
func TestAManagedFactoryThatRefusesToStartIsFailedAndNotRestarted(t *testing.T) {
	w := startManagedWorld(t)
	w.setUp(t, false)
	w.git(t, "rm", "-q", "--cached", ".mcp.json")
	w.git(t, "commit", "-q", "-m", "Drop the MCP config from main")
	w.svc.human(t, "/api/p/acme/start_managed_factory", `{}`)
	w.failedWith(t, ".mcp.json isn't committed on main")
	time.Sleep(2 * time.Second)
	if n := w.starts(); n != 1 {
		t.Fatalf("the service started the Managed Factory %d times, want once:\n%s", n, w.serve.stderr)
	}

	// Committed again, Start would run it; but a Factory started by hand
	// holds the clone's lock, so it fails saying so.
	w.commit(t, "Commit the MCP config again")
	byHand := exec.Command(factoryBin, "--poll", "5s")
	byHand.Dir, byHand.Env = w.repo, w.svc.env
	byHandLog := &codecentraltest.SyncBuffer{}
	byHand.Stdout, byHand.Stderr = io.Discard, byHandLog
	if err := byHand.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { byHand.Process.Kill(); byHand.Wait() })
	lock := filepath.Join(w.home, ".local", "state", "code-central-factory", "acme.json.lock")
	codecentraltest.Eventually(t, func() bool { b, _ := os.ReadFile(lock); return len(b) > 0 }, "the hand-started Factory didn't take the lock:\n%s", byHandLog)
	w.svc.human(t, "/api/p/acme/start_managed_factory", `{}`)
	w.failedWith(t, "a Factory is already running for acme (pid "+strconv.Itoa(byHand.Process.Pid)+")")
	if n := w.starts(); n != 2 {
		t.Fatalf("the service started the Managed Factory %d times, want twice:\n%s", n, w.serve.stderr)
	}
}
