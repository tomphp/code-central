// Package factory is the local Factory, code-central-factory (ADR 0005):
// plain code that claims a Project's Ready Tickets through the HTTP API
// and runs one `claude -p` session per Claim in the Ticket's worktree.
//
// # Parts
//
// The Factory is two parts over one shared registry (Spec
// code-central-934), all unexported types in this package:
//
//   - repositories (repositories.go) is the registry: the Home
//     Repository, the Project's Repositories and its base, and the
//     worktree set-up. Both parts read it; only the lander writes it
//     (replace after a sync, setBase on a Project read).
//   - lander (lander.go) is the landing part: each poll it reads the
//     Project and its Landing Policy, keeps the clones and bases current,
//     lands Accepted work, detects hand merges and merged pull requests,
//     and sweeps the worktrees and Spec Branches it is done with. It owns
//     every "already said" map and all base state, and starts no session.
//   - *factory is the session part: the poll loop, slots and turns,
//     Claims, Chat, Heartbeats, outages, Stage set-up, and the Changed
//     Repositories report and finish check. It holds the registry and the
//     lander as fields.
//
// # The interface between the parts
//
// The session part gives the lander landerHooks, the only things landing
// asks of sessions:
//
//   - stopped: the Factory is halted, draining or paused, so nothing more
//     lands this poll. The landing loops ask it between steps.
//   - turnRunningOn: a turn is running on the Ticket, so the sweep keeps
//     its worktrees.
//
// newLander builds the lander once, in start, over the registry, the
// Client, the Project Key, the shared work hook, the shared output (the
// factory's printf, under its one output mutex) and the hooks. The
// session part then calls only two methods on it:
//
//   - poll, once per poll, after reconciling and before claiming. It
//     returns the Project and whether it was read; when it was, the
//     session part makes the report of what claude accepts (reportModels)
//     until Code Central takes it. Landing never makes that report.
//   - claimingHeld, wherever claiming is gated: a base is missing or has
//     diverged, the MCP config is missing from the base, or a Repository is
//     missing.
//
// The rules that keep the split from changing behaviour:
//
//   - One call to poll per poll, in the place the landing step ran
//     before the split.
//   - Both parts write lines through the same output and report work in
//     flight through the same work value, so a test that settles on
//     Env.Work (ADR 0045) hears landing's git and post steps too. The
//     lander has no timer of its own and takes no clock; every wait stays
//     on Env.Clock in the session part.
//   - The base name is written into the registry by the lander on a
//     Project read, and read by turns there under the registry's mutex.
//   - ADR 0005 is untouched: the Factory is plain code that starts one
//     session per Claim, and the lander starts none.
package factory

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/git"
	"github.com/tomoram/code-central/factory/harness"
	"github.com/tomoram/code-central/home"
)

// Env is everything the Factory touches outside itself, so tests can run
// it in-process.
type Env struct {
	// Dir is the working directory.
	Dir string
	// Environ is the environment: it is read for PATH, HOME and the
	// CLI's variables, and given to every child.
	Environ []string
	// UserHomeDir is the profile folder the state file falls back to when
	// HOME isn't set (home.Lookup); main passes os.UserHomeDir. nil means
	// none.
	UserHomeDir    func() (string, error)
	Stdout, Stderr io.Writer
	// Clock is every timer and timestamp of the Factory's: the wait
	// between polls, the retry pauses, the batch posts, the kill grace,
	// an outage's backoff, Session Events' times and the dates of the
	// model responses posted to Usage. Nil means clock.System. Only the
	// deadlines that bound a call to Code Central or a process stay on
	// real time.
	Clock clock.Clock
	// KillGrace is how long a turn being stopped has after each stop step
	// but the last (SIGINT, SIGTERM; Ctrl-Break on Windows); zero means
	// ten seconds.
	KillGrace time.Duration
	// Backoff is the first wait before resuming turns an outage cut off,
	// doubling with each outage in a row; zero means a minute.
	Backoff time.Duration
	// LockWait is how long, on real time, the Factory retries a state-file
	// lock another process holds before it refuses to start: a child
	// forked as the last Factory exited keeps the lock until it execs.
	// Zero means no retry.
	LockWait time.Duration
	// EventBatchEvery is how often waiting Session Events and token usage
	// are posted; zero means postEvery.
	EventBatchEvery time.Duration
	// EventPostTimeout bounds each post of Session Events, token usage
	// and Heartbeats; zero means postTimeout. It is on real time, as postTimeout
	// is.
	EventPostTimeout time.Duration
	// Signals is the stop signals the Factory gets: the first Ctrl-C
	// (os.Interrupt) drains; a second, SIGTERM or SIGHUP stops the turns
	// at once. Nil means none come.
	Signals <-chan os.Signal
	// Stdin is where a Managed Factory (--managed) reads its controls, a
	// line each: drain drains, as the first Ctrl-C does; stop, or its
	// end, stops the turns at once. Any other Factory ignores it. Nil
	// means none come.
	Stdin io.Reader
	// Work, if set, hears of the Factory's work in flight, so that a test
	// knows when it has settled. The binary sets none.
	Work Work
	// Git is the Git port every git call of the Factory's goes through.
	// Nil means git.Real, with the git on the environment's PATH and
	// Environ.
	Git git.Git
}

func (e Env) getenv(key string) string {
	for i := len(e.Environ) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(e.Environ[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

// killGrace is how long a turn being stopped has after each stop step
// but the last (stopSteps).
func (e Env) killGrace() time.Duration {
	if e.KillGrace > 0 {
		return e.KillGrace
	}
	return 10 * time.Second
}

// home is where the state file is found.
func (e Env) home() home.Lookup {
	return home.Lookup{Getenv: e.getenv, UserHomeDir: e.UserHomeDir}
}

// gitPort is the Git every git call of the Factory's goes through: the
// Env's own, else real git through the git on PATH, failing when there is
// none.
func (e Env) gitPort() (git.Git, error) {
	if e.Git != nil {
		return e.Git, nil
	}
	binary, ok := e.lookPath("git")
	if !ok {
		return nil, errors.New("git isn't on PATH")
	}
	return git.Real{Binary: binary, Environ: e.Environ}, nil
}

// lookPath finds name on the environment's PATH.
func (e Env) lookPath(name string) (string, bool) {
	for _, d := range filepath.SplitList(e.getenv("PATH")) {
		for _, ext := range e.pathExts() {
			p := filepath.Join(d, name+ext)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && executable(fi) {
				return p, true
			}
		}
	}
	return "", false
}

const exitOK = 0

// ExitHumanNeeded is the exit code of a Factory that refused to start or
// stopped for something only the human can fix, as an expired login:
// EX_CONFIG, apart from Go's 2 for a panic and 1 for a fatal log, so the
// service doesn't restart it (ADR 0083).
const ExitHumanNeeded = api.ExitHumanNeeded

// options are the Factory's flags. There is no config file.
type options struct {
	poll    time.Duration
	bypass  bool
	noChat  bool
	model   string
	effort  string
	project string
	verbose bool
	harness string
	// managed is a Factory the service runs, which takes its stop
	// controls on stdin.
	managed bool
	// harnessArgs are what follows -- on the command line: flags of the
	// chosen Harness that every start and resume passes as given.
	harnessArgs []string
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("code-central-factory", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Int("parallel", 0, "removed: Parallel Turns is the Project's setting, in Project Options' Factories section")
	fs.DurationVar(&o.poll, "poll", 30*time.Second, "how often to look for work when no wake from Code Central comes sooner (at least 5s)")
	fs.BoolVar(&o.bypass, "bypass-permissions", false, "run every session in bypassPermissions mode")
	fs.BoolVar(&o.noChat, "no-chat", false, "don't report Chat support: the Project's Chat is unavailable through this Factory")
	fs.StringVar(&o.model, "model", "", "the model for every start and resume a Ticket's model Tag doesn't set")
	fs.StringVar(&o.effort, "effort", "", "the effort for every start and resume a Ticket's effort Tag doesn't set")
	fs.String("base", "", "removed: the base is the Project's Base branch setting")
	fs.BoolVar(&o.verbose, "verbose", false, "print a line for each tool call the agents make")
	fs.StringVar(&o.project, "project", "", "Project Key (default $CODE_CENTRAL_PROJECT, else the nearest .mcp.json)")
	fs.StringVar(&o.harness, "harness", defaultHarness, "the coding-agent CLI that runs the turns: "+harnessNames())
	fs.BoolVar(&o.managed, managedFlag, false, "")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: code-central-factory [flags] [-- <Harness Args>]")
		fmt.Fprintln(stderr, "\n<Harness Args> are flags of the --harness CLI, such as --chrome for claude, passed as given to every start and resume.")
		fmt.Fprintln(stderr, "\nFlags:")
		printFlags(fs)
	}
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if err := refuseRemoved(fs); err != nil {
		return o, err
	}
	if _, known := harnessBuilders[o.harness]; !known {
		return o, fmt.Errorf("--harness %q isn't one this Factory runs: use %s", o.harness, harnessNames())
	}
	if rest := fs.Args(); len(rest) > 0 {
		if i := len(args) - len(rest) - 1; i < 0 || args[i] != "--" {
			return o, fmt.Errorf("unexpected argument %q", rest[0])
		}
		if err := checkHarnessArgs(o.harness, rest); err != nil {
			return o, err
		}
		o.harnessArgs = rest
	}
	if o.poll < 5*time.Second {
		return o, errors.New("--poll must be at least 5s")
	}
	return o, nil
}

// managedFlag is the service's flag for a Managed Factory, left out of
// the usage: a human never passes it.
const managedFlag = "managed"

// printFlags prints the usage of every flag but managedFlag.
func printFlags(fs *flag.FlagSet) {
	shown := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
	shown.SetOutput(fs.Output())
	fs.VisitAll(func(fl *flag.Flag) {
		if fl.Name != managedFlag {
			shown.Var(fl.Value, fl.Name, fl.Usage)
		}
	})
	shown.PrintDefaults()
}

// removedFlags are the flags kept only to be refused, each with where its
// setting has moved.
var removedFlags = map[string]string{
	"base":     "--base is gone: the base is the Project's setting now; set it in Project Options' Base branch field",
	"parallel": "--parallel is gone: Parallel Turns is the Project's setting now; set it in Project Options' Factories section",
}

func refuseRemoved(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(fl *flag.Flag) {
		if moved, ok := removedFlags[fl.Name]; ok && err == nil {
			err = errors.New(moved)
		}
	})
	return err
}

// Run runs the Factory until ctx ends and returns its exit code.
func Run(ctx context.Context, args []string, e Env) int {
	if e.Clock == nil {
		e.Clock = clock.System{}
	}
	// Busy from the first line until the first poll takes over.
	startingUp := work{e.Work}.busy("starting up")
	o, err := parseFlags(args, e.Stderr)
	if err != nil {
		startingUp()
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		fmt.Fprintln(e.Stderr, "code-central-factory: refusing to start:", err)
		return ExitHumanNeeded
	}
	f, err := start(e, o)
	if err != nil {
		fmt.Fprintln(e.Stderr, "code-central-factory: refusing to start:", err)
		startingUp()
		return ExitHumanNeeded
	}
	f.polling.end = startingUp
	defer f.lock.Close()
	f.printf("harness: %s", f.harness.Name())
	f.printf("base: %s", f.repos.baseBranch())
	if len(o.harnessArgs) > 0 {
		f.printf("passing to every %s turn: %s", f.harness.Name(), harness.JoinArgs(o.harnessArgs))
	}
	if o.bypass {
		f.printf("warning: --bypass-permissions: every session runs in bypassPermissions mode, with no permission checks")
	}
	f.repos.prune(f.repos.home)
	ctx, f.stop = context.WithCancel(ctx)
	defer f.stop()
	go f.watchSignals(ctx, f.starting("the signal watch"))
	if o.managed && e.Stdin != nil {
		go f.readControls(ctx, e.Stdin, f.starting("the control reader"))
	}
	f.events.start()
	f.usage.start()
	go f.heartbeats.run()
	chatDone := make(chan struct{})
	chatStarting := f.starting("the Chat loop")
	go func() {
		defer close(chatDone)
		f.chatLoop(ctx, chatStarting)
	}()
	wakeDone := make(chan struct{})
	wakeStarting := f.starting("the wake loop")
	go func() {
		defer close(wakeDone)
		f.wakeLoop(ctx, wakeStarting)
	}()
	f.restart(ctx)
	f.loop(ctx)
	// A running Chat reply ends before the last flushes.
	<-chatDone
	<-wakeDone
	// Stopping or draining makes one last flush of each, side by side, so
	// a hung Code Central holds up the stop one postTimeout at most.
	var flushed sync.WaitGroup
	// The stopping Heartbeat goes with them, under the same timeout.
	for _, close := range []func(){f.events.close, f.usage.close, func() { f.heartbeats.close(f.stopNote()) }} {
		flushed.Go(close)
	}
	flushed.Wait()
	if reason := f.stoppedFor(); reason != "" {
		fmt.Fprintln(e.Stderr, "code-central-factory: stopped:", reason)
		return ExitHumanNeeded
	}
	return exitOK
}

// starting is the line of work of a goroutine about to start, busy
// starting what (its parts, joined) until it first rests.
func (f *factory) starting(what ...string) *stint {
	s := &stint{w: f.work}
	if f.work.hook != nil {
		s.end = f.work.busy("starting ", strings.Join(what, ""))
	}
	return s
}

// stopFor stops the Factory for a reason only the human can fix: the
// loop ends and running turns are stopped. Claims are kept.
func (f *factory) stopFor(reason string) {
	f.stopMu.Lock()
	if f.stopReason == "" {
		f.stopReason = reason
		f.printf("stopping: %s", reason)
	}
	f.stopMu.Unlock()
	f.halt()
}

// halt stops the Factory, handing the stop's busy work to the poll loop,
// which takes it up once it has started stopping the turns, unless it
// has ended already.
func (f *factory) halt() {
	f.wakeMu.Lock()
	if !f.loopDone {
		f.stopWork.give(f.work.busy("stopping"))
	}
	f.wakeMu.Unlock()
	f.stop()
}

func (f *factory) stoppedFor() string {
	f.stopMu.Lock()
	defer f.stopMu.Unlock()
	return f.stopReason
}

// printf prints one line to stdout; turns print from their own goroutines.
func (f *factory) printf(format string, args ...any) {
	f.outMu.Lock()
	defer f.outMu.Unlock()
	fmt.Fprintf(f.e.Stdout, format+"\n", args...)
}

// factory is a started Factory.
type factory struct {
	e Env
	o options
	// repos is the registry of the Home Repository, the Project's
	// Repositories and its base, and of their worktrees.
	repos *repositories
	// lander is the landing part, which the poll calls once per poll and
	// asks whether claiming is held; start builds it.
	lander     *lander
	project    string
	host       string // the machine, as the Heartbeats name it
	client     *client.Client
	events     *sender[api.SessionEvent]  // posts Session Events
	usage      *sender[api.UsageResponse] // posts model responses' token usage
	planLimits latestPlanLimits           // the latest Plan Limits, sent on each Heartbeat
	state      *stateFile
	lock       *os.File // held for the Factory's whole life

	outMu sync.Mutex
	mu    sync.Mutex           // guards turns, ended, info and backInReady
	turns map[string]*turn     // running turns by Claim ID
	ended map[string]bool      // Claim IDs never to be written with again
	info  map[string]claimInfo // what the lines say of each held Claim, by Claim ID
	// backInReady is when each Ticket's turn ended with it back in Ready,
	// as when the agent gave up, by Ticket ID: it isn't claimed again
	// until the next timed poll, so the wake at its turn's end doesn't
	// claim it again at once, and again, without end.
	backInReady map[string]time.Time
	turnsDone   sync.WaitGroup

	// reportedChanged is the Changed Repositories last reported for each
	// held Claim, by Claim ID, so a report goes only when they change;
	// the poll's own.
	reportedChanged map[string]string
	// harness is the Factory's Harness.
	harness harness.Harness
	// accepts is what the Harness said it accepts, read at startup.
	accepts harness.Accepts
	// runner runs the Harness's Turns, built at startup once accepts is read.
	runner *turnRunner
	// modelsReported is whether Code Central has taken the report of
	// accepts; until it has, each poll that reads the Project tries.
	modelsReported bool

	// restarted is the saved Claims a stop cut off, to resume as cut off
	// once a slot is free; the poll's own.
	restarted []claim
	// stops is, by Claim ID, the held Claims the Factory has seen Stopped
	// and owes a resume: true while Stopped, false once Resumed; the
	// poll's own.
	stops map[string]bool
	// parallelTurns is the most Claim Turns running at once: the
	// Project's Parallel Turns as last read, the default until then; the
	// poll's own.
	parallelTurns int
	// permissions are what every Turn is given, as the poll last read them.
	permissions *permissions
	// lostClaims are the claims whose answer was lost on every try, oldest
	// first, sent again at each poll until Code Central answers; each
	// holds a slot meanwhile. They last this run only; the poll's own.
	lostClaims []api.ClaimInput

	pauseMu sync.Mutex
	pause   *pause // set during an outage

	// stop ends the loop early; stopReason says why, for a Factory that
	// stops itself.
	stop       context.CancelFunc
	stopMu     sync.Mutex
	stopReason string
	stoppedBy  string // what force-stopped the Factory, if anything did
	drained    bool   // the drain finished with every turn ended
	heartbeats *heartbeater

	// drainCh is closed by a drain: no more claiming, resuming
	// or landing, and the Factory exits once its running turns end.
	drainCh   chan struct{}
	drainOnce sync.Once
	// wakeCh holds a wake for the poll loop, as the end of its busy work:
	// one at most, so any number of wakes during a poll make one more
	// poll. pollsOver is set once the poll loop drains or stops, and
	// takes no more, and loopDone once it has ended, and takes up no
	// stop; wakeMu guards both, ordering a wake or a stop against them.
	wakeCh    chan func()
	wakeMu    sync.Mutex
	pollsOver bool
	loopDone  bool

	// work hears of the Factory's work in flight (Env.Work). polling is
	// the poll loop's line of it, and polls the number of polls so far;
	// both the poll's own. drainWork and stopWork hand the busy work of a
	// drain or a stop to the poll loop, which takes it up.
	work      work
	polling   stint
	polls     int
	drainWork handoff
	stopWork  handoff
}

// newFactory is a factory with nothing found out yet: start fills in the
// rest.
func newFactory(e Env, o options) *factory {
	w := work{e.Work}
	f := &factory{e: e, o: o, drainCh: make(chan struct{}), wakeCh: make(chan func(), 1), work: w, polling: stint{w: w}, drainWork: newHandoff(), stopWork: newHandoff(), turns: map[string]*turn{}, ended: map[string]bool{}, info: map[string]claimInfo{}, backInReady: map[string]time.Time{}, reportedChanged: map[string]string{}, stops: map[string]bool{}, parallelTurns: domain.DefaultParallelTurns, permissions: newPermissions()}
	f.repos = newRepositories(f.printf)
	return f
}

// hooks is what the landing part asks of the sessions: whether the
// Factory is halted, draining or paused, so nothing more lands this poll,
// and whether a turn is running on a Ticket, whose worktrees the sweep
// keeps.
func (f *factory) hooks() landerHooks {
	return landerHooks{
		stopped:       func(ctx context.Context) bool { return f.halted(ctx) || f.paused() },
		turnRunningOn: f.turnRunningOn,
	}
}

// start makes every start-up check, refusing with the reason.
func start(e Env, o options) (*factory, error) {
	f := newFactory(e, o)
	g, err := e.gitPort()
	if err != nil {
		return nil, err
	}
	f.repos.git = g
	top, err := g.TopLevel(e.Dir)
	if err != nil {
		return nil, fmt.Errorf("not in a git repository (%s)", e.Dir)
	}
	home := f.repos.newRepository("", top)
	home.home = true
	f.repos.home = home
	if err := f.checkGitVersion(); err != nil {
		return nil, err
	}
	project, err := client.ResolveProject(e.Dir, o.project, e.getenv)
	if err != nil {
		return nil, err
	}
	if project == "" {
		return nil, errors.New("no Project: pass --project <key>, set CODE_CENTRAL_PROJECT, or run `code-central init` in the repository")
	}
	f.project = project
	// The Home Repository is named by the Project Key.
	home.name = project
	f.repos.replace(map[string]*repository{project: home}, []*repository{home})
	if f.harness, err = newHarness(e, o, project); err != nil {
		return nil, err
	}
	if err := writable(home.worktrees); err != nil {
		return nil, fmt.Errorf("can't use the worktree folder %s: %v", home.worktrees, err)
	}
	f.client = client.New(client.ServiceURL(e.getenv))
	every := e.EventBatchEvery
	if every <= 0 {
		every = postEvery
	}
	f.host = hostname()
	timeout := e.EventPostTimeout
	if timeout <= 0 {
		timeout = postTimeout
	}
	f.heartbeats = newFactoryHeartbeater(f, timeout)
	f.events = newSender(f.client.PostSessionEvents, e.Clock, every, timeout, f.work, "Session Events")
	f.usage = newSender(f.client.PostUsage, e.Clock, every, timeout, f.work, "token usage")
	f.lander = newLander(f.repos, f.client, project, f.harness.MCPConfig(), f.work, f.printf, f.hooks())
	// A Project that can't be read yet is checked on every poll instead.
	p, readErr := f.client.GetProject(context.Background(), project)
	// The base is the Project's, read again on every poll; until it can be
	// read, it is the default.
	base := domain.DefaultBase
	if readErr == nil {
		base = p.Landing.Base
		f.readRunSettings(p)
	}
	f.repos.setBase(base)
	if err := f.lander.checkMCPAtStart(); err != nil {
		return nil, err
	}
	f.accepts = f.harness.Discover(home.dir, f.printf)
	if err := f.checkEffortFlag(); err != nil {
		return nil, err
	}
	f.runner = newTurnRunner(f.harness, e, o.verbose)
	if err := f.harness.VerifyArgs(home.dir, f.printf); err != nil {
		return nil, err
	}
	if readErr == nil {
		f.lander.reportPushRemote(context.Background(), p)
		f.modelsReported = f.reportModels(context.Background())
	}
	statePath, err := e.home().State("code-central-factory", project+".json")
	if err != nil {
		return nil, fmt.Errorf("can't find the state folder: %w", err)
	}
	f.state = &stateFile{path: statePath}
	if err := os.MkdirAll(filepath.Dir(f.state.path), 0o755); err != nil {
		return nil, fmt.Errorf("can't make the state folder: %v", err)
	}
	if f.lock, err = f.state.lock(project, e.LockWait); err != nil {
		return nil, err
	}
	if err := f.state.load(); err != nil {
		f.lock.Close()
		return nil, fmt.Errorf("can't read the state file: %v", err)
	}
	return f, nil
}

// minGit is the oldest git the Factory runs with: landing needs
// `git merge-tree --write-tree`.
var minGit = [2]int{2, 38}

func (f *factory) checkGitVersion() error {
	out, err := f.repos.git.Version()
	if err != nil {
		return err
	}
	// "git version 2.39.3 (Apple Git-146)"
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return fmt.Errorf("can't read the git version from %q", out)
	}
	v := fields[2]
	parts := strings.SplitN(v, ".", 3)
	var major, minor int
	if len(parts) < 2 {
		return fmt.Errorf("can't read the git version from %q", out)
	}
	if _, err := fmt.Sscan(parts[0], &major); err != nil {
		return fmt.Errorf("can't read the git version from %q", out)
	}
	if _, err := fmt.Sscan(parts[1], &minor); err != nil {
		return fmt.Errorf("can't read the git version from %q", out)
	}
	if major < minGit[0] || major == minGit[0] && minor < minGit[1] {
		return fmt.Errorf("git %s is older than %d.%d", v, minGit[0], minGit[1])
	}
	return nil
}

// writable creates dir if need be and checks a file can be made in it.
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return err
	}
	tmp.Close()
	return os.Remove(tmp.Name())
}
