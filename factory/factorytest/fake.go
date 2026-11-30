// The fakes the test binary runs as: the fake claude and copilot
// following their Script, the fake git, and HoldSession's process.

package factorytest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tomoram/code-central/cli"
	_ "github.com/tomoram/code-central/wire"
)

func runFake(data string, args []string) int {
	switch name := strings.TrimSuffix(filepath.Base(args[0]), exeSuffix); name {
	case "claude":
		return runFakeClaude(data, args[1:])
	case "copilot":
		return runFakeCopilot(data, args[1:])
	case "git":
		return runVersionGit(data, args[1:])
	case holdName:
		// Long enough for any test; HoldSession's release kills it sooner.
		time.Sleep(time.Minute)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "factorytest: %s=%s but run as %q, not a fake\n", fakeEnv, data, name)
		return 70
	}
}

var (
	ticketLine = regexp.MustCompile(`(?m)^Ticket: (\S+)$`)
	claimLine  = regexp.MustCompile(`(?m)^Claim: (\S+)$`)
)

// runVersionGit is the version git: it reports the version GitVersion set
// and runs the real git for everything else.
func runVersionGit(data string, args []string) int {
	var g versionGit
	b, err := os.ReadFile(filepath.Join(data, "git.json"))
	if err == nil {
		err = json.Unmarshal(b, &g)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake git:", err)
		return 70
	}
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version") {
		fmt.Println("git version " + g.Version)
		return 0
	}
	cmd := exec.Command(g.Git, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "fake git:", err)
		return 70
	}
	return 0
}

// startupCheck answers the Factory's check of its Harness Args, a -p run
// with no session flag and no prompt, as real claude does with empty
// stdin: an unknown option for one a test named with ClaudeRejects, else
// what ClaudeSays set, else that the input must be provided. It isn't a
// Call. ok is false when args are a turn's.
func startupCheck(data string, args []string) (code int, ok bool) {
	if len(args) == 0 || args[0] != "-p" {
		return 0, false
	}
	for _, a := range args {
		if a == "--session-id" || a == "--resume" {
			return 0, false
		}
	}
	if b, err := os.ReadFile(filepath.Join(data, "rejects.txt")); err == nil {
		for _, bad := range strings.Fields(string(b)) {
			if slices.Contains(args, bad) {
				fmt.Fprintf(os.Stderr, "error: unknown option '%s'\n(Did you mean --chrome?)\n", bad)
				return 1, true
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(data, "says.txt")); err == nil {
		os.Stdout.Write(b)
		return 0, true
	}
	fmt.Fprintln(os.Stderr, "Error: Input must be provided either through stdin or as a prompt argument when using --print")
	return 1, true
}

// runFakeClaude is the fake claude: claude [flags] <prompt>, or claude
// --help, which prints the help ClaudeHelp set, else DefaultHelp, and
// isn't a Call.
func runFakeClaude(data string, args []string) int {
	if slices.Equal(args, []string{"--help"}) {
		help, err := os.ReadFile(filepath.Join(data, "help.txt"))
		if os.IsNotExist(err) {
			help, err = []byte(DefaultHelp), nil
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake claude:", err)
			return 70
		}
		os.Stdout.Write(help)
		return 0
	}
	if code, ok := startupCheck(data, args); ok {
		return code
	}
	wd, _ := os.Getwd()
	c := Call{Args: args, Dir: wd}
	if len(args) > 0 {
		c.Prompt = args[len(args)-1]
	}
	c.SystemPrompt, _ = c.Flag("--append-system-prompt")
	for _, text := range []string{c.SystemPrompt, c.Prompt} {
		if m := ticketLine.FindStringSubmatch(text); m != nil {
			c.Ticket = m[1]
		}
		if m := claimLine.FindStringSubmatch(text); m != nil {
			c.Claim = m[1]
		}
	}
	if s, ok := c.Flag("--session-id"); ok {
		c.Session = s
	} else if s, ok := c.Flag("--resume"); ok {
		c.Session = s
	}
	return runScript(data, c, fakeClaude)
}

// fakeProgram is what a fake Harness program does its own way.
type fakeProgram struct {
	name string
	// script and chatScript are what a run follows with no Script.
	script, chatScript []Step
	// started is the line a run prints first.
	started string
	// interruptEnds is whether SIGINT ends a Wait step, and interrupted
	// the lines the run prints before it exits.
	interruptEnds bool
	interrupted   []string
}

var fakeClaude = fakeProgram{
	name:       "claude",
	script:     DefaultScript,
	chatScript: DefaultChatScript,
	started:    `{"type":"system","subtype":"init","session_id":"{{session}}"}`,
}

// runScript records the run c of p, then follows its Script: the one
// for its Ticket, else for Chat when its prompts name none.
func runScript(data string, c Call, p fakeProgram) int {
	fail := func(args ...any) int {
		fmt.Fprintln(os.Stderr, append([]any{"fake " + p.name + ":"}, args...)...)
		return 70
	}
	c.Harness, c.Env = p.name, environ()
	key, steps := c.Ticket, p.script
	if key == "" {
		key, steps = Chat, p.chatScript
	}
	if b, err := os.ReadFile(filepath.Join(data, "scripts", key+".json")); err == nil {
		steps = nil
		if err := json.Unmarshal(b, &steps); err != nil {
			return fail(err)
		}
	}
	// A test stops a waiting run as soon as it sees the call, so take the
	// stop signals before recording it: none is lost before Wait starts.
	sigs := make(chan os.Signal, 2)
	if slices.ContainsFunc(steps, func(s Step) bool { return s.Wait }) {
		signal.Notify(sigs, waitSignals...)
		defer signal.Stop(sigs)
	}
	b, _ := json.Marshal(c)
	name := fmt.Sprintf("%020d-%d.json", time.Now().UnixNano(), os.Getpid())
	// Write beside calls/ and rename in, so Calls never reads half a file.
	tmp := filepath.Join(data, name)
	err := os.WriteFile(tmp, b, 0o644)
	if err == nil {
		err = os.Rename(tmp, filepath.Join(data, "calls", name))
	}
	if err != nil {
		return fail(err)
	}

	fill := func(s string) string {
		s = strings.NewReplacer("{{ticket}}", c.Ticket, "{{claim}}", c.Claim, "{{session}}", c.Session).Replace(s)
		return headPlaceholder.ReplaceAllStringFunc(s, func(m string) string { return headIn(data, c, headPlaceholder.FindStringSubmatch(m)[1]) })
	}
	fillAll := func(args []string) []string {
		var filled []string
		for _, a := range args {
			filled = append(filled, fill(a))
		}
		return filled
	}
	fmt.Println(fill(p.started))
	noted := 0 // the stop signals the run has noted
	for _, s := range steps {
		dir, err := stepDir(s, c)
		if err != nil {
			return fail(err)
		}
		switch {
		case s.Exit != nil:
			return *s.Exit
		case s.Wait:
			if code, stop := wait(data, key, sigs, &noted, p.interruptEnds); stop {
				if code == interruptedExit {
					for _, l := range p.interrupted {
						fmt.Println(fill(l))
					}
				}
				return code
			}
		case s.Stdout != "":
			fmt.Println(fill(s.Stdout))
		case s.Stderr != "":
			fmt.Fprintln(os.Stderr, fill(s.Stderr))
		case s.UsageFile != "":
			path, ok := c.Flag("--usage-output-file")
			if !ok {
				return fail("usage file: no --usage-output-file in", strings.Join(c.Args, " "))
			}
			if err := os.WriteFile(path, []byte(s.UsageFile), 0o644); err != nil {
				return fail(err)
			}
		case s.Write != nil:
			if err := os.WriteFile(filepath.Join(dir, s.Write.Name), []byte(fill(s.Write.Content)), 0o644); err != nil {
				return fail(err)
			}
		case s.Git != nil:
			filled := fillAll(s.Git)
			out, err := runGit(data, dir, filled)
			if out != "" {
				fmt.Fprintln(os.Stderr, out)
			}
			if err != nil {
				return fail("git", strings.Join(filled, " ")+":", err)
			}
		case s.Need != "":
			if _, err := os.Stat(filepath.Join(dir, s.Need)); err != nil {
				return fail("need", s.Need+":", err)
			}
		case s.CLI != nil:
			filled := fillAll(s.CLI)
			code := cli.Run(context.Background(), filled, cli.Env{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: os.Stderr, Getenv: os.Getenv})
			if code != 0 {
				return fail("code-central", strings.Join(filled, " "), "exited", code)
			}
		}
	}
	return 0
}

// headPlaceholder is {{head}}, the head commit of the run's worktree, or
// {{head:<Repository Name>}}, that of the Repository's worktree.
var headPlaceholder = regexp.MustCompile(`\{\{head(?::([^}]+))?\}\}`)

// headIn is the head commit of the worktree of the Repository named
// repository in the run c, or of the run's own for "": what a session
// reads to finish with, read as a Git step does (runGit, with the data
// folder data). It is "" when it can't be read, which the finish then
// refuses.
func headIn(data string, c Call, repository string) string {
	dir, err := stepDir(Step{In: repository}, c)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake claude:", err)
		return ""
	}
	out, err := runGit(data, dir, []string{"rev-parse", "HEAD"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake claude: git rev-parse HEAD:", err)
		return ""
	}
	return out
}

// runGit runs git with args in dir, or the run's working directory for
// "", and returns its trimmed output: through the rig's relay to the
// Fake git when the data folder names one (relayFile), else on real git,
// passing on what git prints to stderr.
func runGit(data, dir string, args []string) (string, error) {
	relay, err := os.ReadFile(filepath.Join(data, relayFile))
	switch {
	case err == nil:
		if dir == "" {
			if dir, err = os.Getwd(); err != nil {
				return "", err
			}
		}
		return relayGit(string(relay), dir, args)
	case !os.IsNotExist(err):
		return "", err
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// stepDir is where s runs in the run c: the worktree of the Repository
// s names, the one of c's --add-dir folders at <Name>.worktrees/<ticket
// or chat>, else "", the run's working directory.
func stepDir(s Step, c Call) (string, error) {
	if s.In == "" {
		return "", nil
	}
	for _, d := range c.Values("--add-dir") {
		if filepath.Base(filepath.Dir(d)) == s.In+".worktrees" {
			return d, nil
		}
	}
	return "", fmt.Errorf("no --add-dir is Repository %s's worktree: %q", s.In, c.Values("--add-dir"))
}

// wait is the fake's Wait step: it returns when the test continues the
// run, or with stop set when a signal on sigs ends it, counting each
// signal it notes in noted. While it waits it keeps the marker
// waiting/<key> (Settle's), holding noted, and removes it before it
// leaves: before it takes the continue file, so the marker is gone once
// Continue returns.
func wait(data, key string, sigs <-chan os.Signal, noted *int, interruptEnds bool) (code int, stop bool) {
	note := func(s string) {
		f, err := os.OpenFile(filepath.Join(data, "signals", key), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintln(f, s)
			f.Close()
		}
	}
	marker := filepath.Join(data, "waiting", key)
	mark := func() {
		whileInUse(func() error { return os.WriteFile(marker, []byte(strconv.Itoa(*noted)), 0o644) })
	}
	unmark := func() {
		whileInUse(func() error {
			if err := os.Remove(marker); !os.IsNotExist(err) {
				return err
			}
			return nil
		})
	}
	cont := filepath.Join(data, "continue", key)
	mark()
	for {
		select {
		case s := <-sigs:
			name, code, ends := signalName(s, interruptEnds)
			note(name)
			*noted++
			if ends {
				unmark()
				return code, true
			}
			mark()
		case <-time.After(5 * time.Millisecond):
			if _, err := os.Stat(cont); err != nil {
				continue
			}
			unmark()
			if os.Remove(cont) == nil {
				return 0, false
			}
			mark()
		}
	}
}

// whileInUse runs do again for up to 2s while it fails on a file another
// process holds open, as the rig reading a marker does on Windows.
func whileInUse(do func() error) {
	deadline := time.Now().Add(2 * time.Second)
	for err := do(); inUse(err) && time.Now().Before(deadline); err = do() {
		time.Sleep(10 * time.Millisecond)
	}
}
