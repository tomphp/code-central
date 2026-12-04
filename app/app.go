// Package app is the assembled service: Run opens the store, builds the
// Core and wires its Watcher check modes, usage and timers, serves the
// handler on its listeners, supervises the Watchers and sends
// Notifications, until its context ends. The serve command runs it; it
// is the service's one composition root.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/tomoram/code-central/ciwatcher"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/clonecheck"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/core/phone"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/ids"
	"github.com/tomoram/code-central/issuewatcher"
	"github.com/tomoram/code-central/managedfactory"
	"github.com/tomoram/code-central/notify"
	"github.com/tomoram/code-central/pullrequestwatcher"
	"github.com/tomoram/code-central/server"
	"github.com/tomoram/code-central/store"
	"github.com/tomoram/code-central/tailnet"
	"github.com/tomoram/code-central/usage"
	"github.com/tomoram/code-central/watchers"
	"github.com/tomoram/code-central/web"
	"github.com/tomoram/code-central/workitemwatcher"
)

// Port is Code Central's fixed port. The local `port` setting changes it
// only to work around a real clash.
const Port = 7733

// Options are what the service is run with. The serve command fills them
// from its flags, the local settings and its environment.
type Options struct {
	// Store is the Store to open: its Kind and where it is, already
	// resolved from serve's flags and the local settings.
	Store store.Location
	// Addrs are the addresses to listen on. One this machine doesn't
	// have (no IPv6 loopback) is skipped; one that is taken stops Run.
	Addrs []string
	// Bind is one extra address to listen on (serve's --bind), whose host
	// the Guard also accepts; "" for none. The caller has checked it names
	// one specific IP, never 0.0.0.0 or :: (serve's parseBind).
	Bind string
	// Version is the service's version, sent on every response.
	Version string
	// Stdout gets the line saying where the service listens; Stderr
	// everything else it logs. nil discards it.
	Stdout, Stderr io.Writer
	// Notifier shows OS Notifications; nil sends none, to the laptop or
	// the phone.
	Notifier notify.Sender
	// Tailnet reaches tailscaled, for the Tailnet State the Guard admits
	// the Tailnet Address by; nil keeps the tailnet off.
	Tailnet tailnet.Client
	// OnListening, when set, is called with the bound addresses once the
	// service listens.
	OnListening func(addrs []string)
}

// Run is the service: lock the store (rolling forward an Import,
// migrating an older format, loading every file), then bind, then
// register and serve until ctx ends, and shut down. It returns once
// every Watcher it supervises has stopped, with a
// *store.FormatChangedError once another service has migrated the Store
// past this build's format.
func Run(ctx context.Context, o Options) error {
	if o.Stdout == nil {
		o.Stdout = io.Discard
	}
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	st, err := openStore(o)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	// The Watchers run as the service's own executable, and the Managed
	// Factories as code-central-factory beside it.
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find the service's own executable, which runs the Watchers: %w", err)
	}
	listeners, bindHosts, err := listenAll(o)
	if err != nil {
		return err
	}
	clk := clock.System{}
	c := newCore(st, clk, o, self)
	if err := c.Phone().EnsureKeys(); err != nil {
		closeListeners(listeners)
		return fmt.Errorf("cannot make the VAPID keys Push Notifications are signed with: %w", err)
	}
	host := hostname()
	if err := register(ctx, c, o, host); err != nil {
		closeListeners(listeners)
		return err
	}
	renewal := time.NewTicker(serviceRenewal)
	renewing := make(chan struct{})
	go func() {
		defer close(renewing)
		renewRegistration(ctx, c, renewal.C, o.Stderr, stop)
	}()
	// Once the Watchers have stopped, so no other service takes their
	// Leases while they run, and the renewals, so none renews it again.
	defer func() {
		stop(nil)
		renewal.Stop()
		<-renewing
		if err := c.Deregister(context.Background()); err != nil {
			fmt.Fprintf(o.Stderr, "code-central serve: cannot deregister the service: %v\n", err)
		}
	}()
	c.Factories().LoadFactories()
	c.SearchIndex().Build()
	stopTimers := watchTimers(ctx, c)
	defer stopTimers()
	bound := make([]string, 0, len(listeners))
	for _, l := range listeners {
		bound = append(bound, l.Addr().String())
	}
	handler := newHandler(c, o, followTailnet(ctx, o, listeners[0], c.Phone()), bindHosts)
	c.SetUIURL(uiURL(bound[0]))
	// Serve returns once every Watcher has stopped, so none outlives
	// it; one that does, if the service is killed, exits when the pipe
	// that is its stdin closes.
	superviseCtx, stopSupervising := context.WithCancel(ctx)
	supervised := make(chan struct{})
	defer func() {
		stopSupervising()
		<-supervised
	}()
	err = serveOn(ctx, listeners, handler, func() {
		go func() {
			defer close(supervised)
			supervise(superviseCtx, c, clk, self, host, bound[0], o.Stderr)
		}()
		if o.Notifier != nil {
			// Before OnListening, so the startup summary has been sent by then.
			startNotifying(ctx, c, clk, o, bound[0])
		}
		fmt.Fprintf(o.Stdout, "Code Central %s listening on %v (store: %s)\n", o.Version, bound, o.Store)
		if o.OnListening != nil {
			o.OnListening(bound)
		}
	})
	var changed *store.FormatChangedError
	if errors.As(context.Cause(ctx), &changed) {
		return changed
	}
	return err
}

// openStore locks and opens the Store, whatever its Kind, saying so
// when it migrated it.
func openStore(o Options) (store.OpenedStore, error) {
	st, err := store.OpenAt(o.Store)
	if err != nil {
		return nil, fmt.Errorf("cannot open the store: %w", err)
	}
	switch m := st.Migrated(); {
	case m == nil:
	case m.Backup == "":
		// A Postgres Store, migrated in one transaction: its database's
		// own backups are its backup.
		fmt.Fprintf(o.Stderr, "code-central serve: migrated the store from format %d to %d, in one transaction\n", m.From, m.To)
	default:
		fmt.Fprintf(o.Stderr, "code-central serve: migrated the store from format %d to %d; the old store is kept at %s\n",
			m.From, m.To, m.Backup)
	}
	return st, nil
}

// serviceRenewal is how often the service renews its Service
// Registration and its Watcher Leases: store.ServiceRenewal, but in
// tests.
var serviceRenewal = store.ServiceRenewal

// hostname is this machine's name, as the service registers it and as
// the Managed Factories name the host they run on.
func hostname() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "unknown"
	}
	return host
}

// register names the service, with an ID of its own, host and its
// version, and writes its Service Registration (ADR 0068): a Store
// another service has migrated past this build's format refuses it.
func register(ctx context.Context, c *core.Core, o Options, host string) error {
	c.SetService(core.Service{ID: ids.Random{}.ClaimID(), Host: host, Version: o.Version})
	if err := c.Register(ctx); err != nil {
		return fmt.Errorf("cannot register the service in the store: %w", err)
	}
	return nil
}

// renewRegistration renews the service's Registration on each tick until
// ctx ends. One that finds the Store migrated past this build's format
// stops the service, with stop, so it writes no more; another error is
// logged, and the next tick tries again.
func renewRegistration(ctx context.Context, c *core.Core, tick <-chan time.Time, log io.Writer, stop context.CancelCauseFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
		err := c.Register(ctx)
		var changed *store.FormatChangedError
		switch {
		case errors.As(err, &changed):
			stop(err)
			return
		case err != nil:
			fmt.Fprintf(log, "code-central serve: cannot renew the service's registration: %v\n", err)
		}
	}
}

// listenAll binds o.Addrs and then o.Bind, warning about the latter.
// bindHosts is the Bind address's host, for the Guard.
func listenAll(o Options) (listeners []net.Listener, bindHosts []string, err error) {
	listeners, err = listen(o.Addrs)
	if err != nil {
		return nil, nil, err
	}
	if o.Bind == "" {
		return listeners, nil, nil
	}
	host, _, err := net.SplitHostPort(o.Bind)
	if err != nil {
		closeListeners(listeners)
		return nil, nil, err
	}
	l, err := listenOne(o.Bind)
	if err != nil {
		closeListeners(listeners)
		return nil, nil, err
	}
	fmt.Fprintf(o.Stderr, "code-central serve: --bind: also listening on %s; anything that can reach it can act "+
		"as the human, so use a Docker bridge address, never a LAN address\n", l.Addr())
	return append(listeners, l), []string{host}, nil
}

// newCore is the Core on st, with usage and the Watchers' check modes,
// which run as self.
func newCore(st store.Store, clk clock.System, o Options, self string) *core.Core {
	c := core.New(st, clk, ids.Random{})
	c.SetLog(o.Stderr)
	c.SetUsage(usage.NewRecorder(st.Usage(), clk, time.Local, o.Stderr))
	c.SetCICheck(ciwatcher.Checker(self, os.Environ()))
	c.SetIssuesCheck(issuewatcher.Checker(self, os.Environ()))
	c.SetAzureBoardsCheck(workitemwatcher.Checker(self, os.Environ()))
	c.SetPullRequestCheck(pullrequestwatcher.Checker(self, os.Environ()))
	c.SetClonePathCheck(clonecheck.Check)
	return c
}

// watchTimers publishes the changes time alone makes, timed reasons and
// the Factory's status, until ctx ends; stop stops their tickers.
func watchTimers(ctx context.Context, c *core.Core) (stop func()) {
	ticker := time.NewTicker(time.Minute)
	go c.WatchTimedReasons(ctx, ticker.C, func(project, ticketID string) {
		c.Events().Publish(events.Event{Type: events.TicketChanged, Project: project, ID: ticketID})
	})
	factoryTicker := time.NewTicker(10 * time.Second)
	go c.Factories().WatchFactoryStatus(ctx, factoryTicker.C, func(project string) {
		c.Events().Publish(events.Event{Type: events.ProjectChanged, Project: project})
	})
	return func() {
		ticker.Stop()
		factoryTicker.Stop()
	}
}

// newHandler is the service's handler: the API, MCP and the UI, behind
// the Guard, stamped with the version.
func newHandler(c *core.Core, o Options, tailnetState func() tailnet.State, bindHosts []string) http.Handler {
	return server.Versioned(server.Handler(c, web.Handler(), o.Stderr, tailnetState, bindHosts...), o.Version)
}

// tailnetRecheck is how often the tailnet module looks at the Serve
// config again, as tailscaled's bus says nothing when it changes.
const tailnetRecheck = 10 * time.Second

// followTailnet follows tailscaled for the Tailnet State of the service's
// port, l's, until ctx ends, logging each change and telling the phone;
// nil without o.Tailnet.
func followTailnet(ctx context.Context, o Options, l net.Listener, p *phone.Phone) func() tailnet.State {
	if o.Tailnet == nil {
		return nil
	}
	recheck := time.NewTicker(tailnetRecheck)
	context.AfterFunc(ctx, recheck.Stop)
	t := tailnet.Start(ctx, tailnet.Config{
		Client:  o.Tailnet,
		Port:    l.Addr().(*net.TCPAddr).Port,
		Log:     o.Stderr,
		Recheck: recheck.C,
	})
	go tellThePhone(ctx, t, p)
	return t.State
}

// supervise runs every kind of Watcher the Projects configure, as self,
// and the Managed Factories set to run on host, as code-central-factory
// beside self, pointed at the service on bound, until ctx ends. It returns
// once every Watcher and Managed Factory has stopped.
func supervise(ctx context.Context, c *core.Core, clk clock.System, self, host, bound string, log io.Writer) {
	environ := append(os.Environ(), "CODE_CENTRAL_URL=http://"+bound)
	var wg sync.WaitGroup
	wg.Add(2)
	go superviseTicking(&wg, func(tick, leases <-chan time.Time) {
		watchers.Supervise(ctx, watchers.Supervision{
			Projects: c,
			Kinds:    []watchers.Kind{ciwatcher.Kind, issuewatcher.Kind, pullrequestwatcher.Kind, workitemwatcher.Kind},
			Program:  self, Clock: clk, Tick: tick, LeaseTick: leases, Log: log, Environ: environ,
		})
	})
	go superviseTicking(&wg, func(tick, leases <-chan time.Time) {
		managedfactory.Supervise(ctx, managedfactory.Supervision{
			Projects: c, Program: filepath.Join(filepath.Dir(self), "code-central-factory"+exeSuffix), Host: host,
			Clock: clk, Tick: tick, LeaseTick: leases, Log: log, Logs: c.FactoryLog(), Environ: environ,
		})
	})
	wg.Wait()
}

// superviseTicking runs one supervision with its tickers: a minute's, to
// look again at what should run, and the Leases', every serviceRenewal.
func superviseTicking(wg *sync.WaitGroup, supervise func(tick, leases <-chan time.Time)) {
	defer wg.Done()
	tick, leases := time.NewTicker(time.Minute), time.NewTicker(serviceRenewal)
	defer tick.Stop()
	defer leases.Stop()
	supervise(tick.C, leases.C)
}

// exeSuffix ends the name of a program: .exe on Windows.
var exeSuffix = func() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}()

// startNotifying sends the startup summary and then Notifications as
// Needs Me changes, until ctx ends.
func startNotifying(ctx context.Context, c *core.Core, clk clock.System, o Options, bound string) {
	notify.Start(ctx, notify.Config{Source: c, Clock: clk, Sender: notifications(ctx, c, o), BaseURL: uiURL(bound), Log: o.Stderr})
}

// shutdownLimit bounds how long serve waits for in-flight requests.
const shutdownLimit = 10 * time.Second

// serveOn serves handler on listeners until ctx ends, then shuts down:
// it stops accepting, lets in-flight requests (writes) finish, and ends
// held long-polls, whose request contexts derive from ctx (each returns
// its current State and `wait` retries until serve is back).
func serveOn(ctx context.Context, listeners []net.Listener, handler http.Handler, started func()) error {
	srv := &http.Server{
		Handler: handler, ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		go func() { errs <- srv.Serve(l) }()
	}
	if started != nil {
		started()
	}
	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			srv.Close()
			return err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownLimit)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// uiURL is the address a Notification click opens: localhost on the
// bound port, as .mcp.json names it.
func uiURL(bound string) string {
	_, port, err := net.SplitHostPort(bound)
	if err != nil {
		port = fmt.Sprint(Port)
	}
	return "http://localhost:" + port
}

// listen binds every address, refusing to start if any is taken. An
// address this machine doesn't have (no IPv6 loopback) is skipped.
func listen(addrs []string) ([]net.Listener, error) {
	var out []net.Listener
	for _, a := range addrs {
		l, err := net.Listen("tcp", a)
		if addrNotAvail(err) && len(addrs) > 1 {
			continue
		}
		if err != nil {
			closeListeners(out)
			return nil, listenError(a, err)
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("could not bind any of %v", addrs)
	}
	return out, nil
}

func listenOne(addr string) (net.Listener, error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, listenError(addr, err)
	}
	return l, nil
}

func listenError(addr string, err error) error {
	if addrInUse(err) {
		return fmt.Errorf("%s is already in use by another program (is another code-central serve running?); "+
			"refusing to start. To move Code Central, set `port` in the local settings and point agents at it with CODE_CENTRAL_URL", addr)
	}
	return fmt.Errorf("cannot listen on %s: %w", addr, err)
}

func closeListeners(ls []net.Listener) {
	for _, l := range ls {
		l.Close()
	}
}
