// Package factorytest is a fake code-central-factory for testing the
// service's supervision of the Managed Factories: the test binary itself,
// installed under a folder named for how it behaves, so a test can have
// the Factory crash, refuse to start, echo its controls or never exit.
package factorytest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/managedfactory"
)

// fakeEnv names the fakes' data folder; set, the test binary is a fake
// code-central-factory.
const fakeEnv = "MANAGEDFACTORYTEST_FAKE"

// Main runs the tests, or the fake code-central-factory the test binary
// was started as.
func Main(m *testing.M) {
	if data := os.Getenv(fakeEnv); data != "" {
		os.Exit(run(data, os.Args))
	}
	os.Exit(m.Run())
}

// The variants: the folder the fake is installed under names what it
// does.
const (
	// Crashing waits while crashes are held, then panics, as a Factory
	// that broke does.
	Crashing = "crashing"
	// Quitting exits 0 at once, which the supervisor treats as a crash.
	Quitting = "quitting"
	// Refusing refuses to start, for the human, as an uncommitted
	// .mcp.json makes the Factory do.
	Refusing = "refusing"
	// Expired stops for the human, as an expired login makes the Factory
	// do.
	Expired = "expired"
	// Echo writes its working directory, environment and arguments, then
	// each control it reads from stdin, exiting on the first.
	Echo = "echo"
	// Lingering writes each control, exiting only on stop or when stdin
	// closes.
	Lingering = "lingering"
	// Stubborn ignores stdin and never exits until it is killed.
	Stubborn = "stubborn"
	// Chatty writes more lines than the Factory Log keeps, then waits for
	// stdin to close.
	Chatty = "chatty"
	// Missing is never installed.
	Missing = "missing"
)

// The fake's files in the data folder: a line in runs for each run, and
// while hold exists, Crashing waits before crashing.
const (
	runsFile = "runs"
	holdFile = "hold"
)

// Refusal and Expiry are the reasons Refusing and Expired give.
const (
	Refusal = ".mcp.json isn't committed on main"
	Expiry  = "the login expired"
)

// ChattyLines is how many lines Chatty writes.
const ChattyLines = managedfactory.LogLines + 200

func run(data string, args []string) int {
	if err := appendLine(filepath.Join(data, runsFile), "run"); err != nil {
		fmt.Fprintln(os.Stderr, "fake code-central-factory:", err)
		return 70
	}
	switch variant := filepath.Base(filepath.Dir(args[0])); variant {
	case Crashing:
		return crash(data)
	case Quitting:
		fmt.Println("done")
		return 0
	case Refusing:
		fmt.Fprintln(os.Stderr, "code-central-factory: refusing to start: "+Refusal)
		return api.ExitHumanNeeded
	case Expired:
		fmt.Fprintln(os.Stderr, "code-central-factory: stopped: "+Expiry)
		return api.ExitHumanNeeded
	case Echo:
		return echo(args, true)
	case Lingering:
		return echo(args, false)
	case Stubborn:
		for {
			time.Sleep(time.Hour)
		}
	case Chatty:
		for i := 1; i <= ChattyLines; i++ {
			fmt.Printf("line %d\n", i)
		}
		io.Copy(io.Discard, os.Stdin)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "fake code-central-factory: no variant %q\n", variant)
		return 70
	}
}

func crash(data string) int {
	for {
		if _, err := os.Stat(filepath.Join(data, holdFile)); err != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Fprint(os.Stderr, "starting the Factory\npanic: the Factory broke on purpose\n")
	return 2
}

// echo writes where and how the fake was started, then each control it
// reads, exiting on the first when exitOnFirst, else on stop; stdin
// closing ends it either way.
func echo(args []string, exitOnFirst bool) int {
	wd, _ := os.Getwd()
	fmt.Println("cwd:", wd)
	fmt.Println("project:", os.Getenv("CODE_CENTRAL_PROJECT"))
	fmt.Println("url:", os.Getenv("CODE_CENTRAL_URL"))
	fmt.Println("args:", strings.Join(args[1:], " "))
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		control := in.Text()
		fmt.Println("control:", control)
		if exitOnFirst || control == "stop" {
			return 0
		}
	}
	fmt.Println("control: EOF")
	return 0
}

func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// exeSuffix ends the name of a program: .exe on Windows.
var exeSuffix = func() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}()

// Harness is one fake code-central-factory's world: its variants and
// their data folder.
type Harness struct {
	t    testing.TB
	root string
	data string
}

// New sets up a Harness in a folder of t's.
func New(t testing.TB) *Harness {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "data")
	must(t, os.Mkdir(data, 0o755))
	return &Harness{t: t, root: root, data: data}
}

// Program is the fake as variant, installed as code-central-factory in a
// folder named variant; Missing names one that isn't there.
func (h *Harness) Program(variant string) string {
	h.t.Helper()
	dir := filepath.Join(h.root, variant)
	dst := filepath.Join(dir, "code-central-factory"+exeSuffix)
	if _, err := os.Stat(dst); err == nil || variant == Missing {
		return dst
	}
	must(h.t, os.MkdirAll(dir, 0o755))
	h.install(dst)
	return dst
}

// install puts the test binary at dst: a hard link, or a copy where the
// link can't be made.
func (h *Harness) install(dst string) {
	self, err := os.Executable()
	must(h.t, err)
	if os.Link(self, dst) == nil {
		return
	}
	src, err := os.Open(self)
	must(h.t, err)
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	must(h.t, err)
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	must(h.t, err)
}

// Runs is how many times a fake has started.
func (h *Harness) Runs() int {
	b, err := os.ReadFile(filepath.Join(h.data, runsFile))
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "\n")
}

// HoldCrashes makes Crashing run until ReleaseCrashes before it crashes.
func (h *Harness) HoldCrashes() {
	h.t.Helper()
	must(h.t, os.WriteFile(filepath.Join(h.data, holdFile), nil, 0o644))
}

// ReleaseCrashes lets a held Crashing crash.
func (h *Harness) ReleaseCrashes() {
	h.t.Helper()
	must(h.t, os.Remove(filepath.Join(h.data, holdFile)))
}

// Environ is the test's environment with the fakes' data folder named.
// Under the race detector a program sleeps a second before it exits; the
// fakes don't, so one that exits on stop does so within the stop limit.
func (h *Harness) Environ() []string {
	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, fakeEnv+"=") {
			env = append(env, kv)
		}
	}
	return append(env, fakeEnv+"="+h.data, "GORACE=atexit_sleep_ms=0")
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
