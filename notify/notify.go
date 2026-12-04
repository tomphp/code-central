// Package notify sends OS Notifications when an agent is stopped and
// waiting on the human: a new Round, a new Failure Report, a Claim
// turning Silent, a Claim turning Long (once per Claim), a Ticket going
// to CI failed (once per pushed commit), or a Project's
// Watcher, such as its CI Watcher, going into an error (once each time,
// not once per poll).
// It listens to core's change notices and also looks at every Ticket on its own timer, as the spec has it: serve's
// core.WatchTimedReasons does publish a notice when a Claim turns Silent, but
// the events bus drops notices for a slow subscriber, and the timer is
// what still catches a crossing (or a Round) whose notice was dropped,
// and works wherever WatchTimedReasons isn't running. Events are gathered over Window into one Notification or one
// summary. At startup it sends one summary if Needs Me is not empty.
package notify

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/events"
)

// Window is how long notify gathers events into one Notification.
const Window = 15 * time.Second

// Tick is how often notify looks at every Ticket: for a Claim turning
// Silent and for anything a dropped change notice hid.
const Tick = time.Minute

// Notification is one Notification, shown on the laptop and sent to the
// phone. URL is opened on a click of the OS Notification where the
// platform allows it; Path is the UI's view a tap on the Push Notification
// opens. Tag is what it is about, so a newer Notification about the same
// thing replaces the older one on the phone.
type Notification struct {
	Title string
	Body  string
	URL   string
	Tag   string
	Path  string
}

// summaryTag tags a summary, so each replaces the last.
const summaryTag = "code-central"

// focusPath is the Focus view; a Ticket's opens it on the Ticket.
const focusPath = "/?view=focus"

// Sender shows a Notification. It must not wait for the human.
type Sender interface {
	Send(Notification) error
}

// Source is what notify reads; *core.Core is one.
type Source interface {
	Events() *events.Bus
	Attention(context.Context) []api.AttentionTicket
	AttentionOf(ctx context.Context, project, id string) (api.AttentionTicket, bool)
	WatcherAttention(context.Context) []api.WatcherAttention
	ManagedFactoryAttention(context.Context) []api.ManagedFactoryAttention
}

// Config wires notify.
type Config struct {
	Source Source
	Clock  clock.Clock
	Sender Sender
	// BaseURL is the UI's address, such as http://localhost:7733.
	BaseURL string
	// Log receives failures to send; nil discards them.
	Log io.Writer
}

// The reasons that notify.
type reason int

const (
	newRound reason = iota
	newFailure
	silentClaim
	longClaim
	watcherError
	ciFailed
	managedFactoryFailed
	managedFactoryCrashing
)

// reasons is each reason's wording: the one-event title (%s is the
// Ticket ID) and how a summary counts it.
var reasons = [...]struct{ title, one, many string }{
	newRound:    {"%s has a new Round", "new Round", "new Rounds"},
	newFailure:  {"%s has a new Failure Report", "failure", "failures"},
	silentClaim: {"%s has a Silent Claim", "Silent Claim", "Silent Claims"},
	longClaim:   {"%s has a Long Claim", "Long Claim", "Long Claims"},
	// %s is the Project's key, then the kind of Watcher's name; a summary
	// counts it after that name, as in "1 CI Watcher error".
	watcherError: {"%s's %s is in error", "error", "errors"},
	ciFailed:     {"%s's CI failed", "CI failure", "CI failures"},
	// %s is the Project's key.
	managedFactoryFailed:   {"%s's Managed Factory failed", "Managed Factory failure", "Managed Factory failures"},
	managedFactoryCrashing: {"%s's Managed Factory keeps crashing", "crashing Managed Factory", "crashing Managed Factories"},
}

// event is one thing to notify. A Watcher error and a Managed Factory's
// failure or crashing are about a Project, not a Ticket: their ticket
// carries only the Project and, as its title, the error's message, the
// failure's reason or the last line before the crash; watcher is the
// Watcher's kind.
type event struct {
	reason  reason
	ticket  api.AttentionTicket
	watcher api.WatcherKind
}

// Start takes its first look at every Ticket, sends the startup summary if
// Needs Me is not empty, and then watches in the background until ctx
// ends. It returns once the startup summary is sent.
func Start(ctx context.Context, cfg Config) {
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	w := &watcher{cfg: cfg, known: map[string]api.AttentionTicket{}, long: map[longKey]bool{}, ciFailed: map[commitKey]bool{},
		watcherErrors: map[watcherKey]int{}, managed: map[string]api.ManagedFactoryAttention{}}
	// Subscribe before the first look so no change falls between them.
	notices, stop := cfg.Source.Events().Subscribe()
	all := cfg.Source.Attention(ctx)
	for _, t := range all {
		w.known[t.ID] = t
		if t.LongClaim != 0 {
			w.long[longKey{t.ID, t.LongClaim}] = true
		}
	}
	for _, a := range cfg.Source.WatcherAttention(ctx) {
		w.watcherErrors[watcherKey{a.Kind, a.Project}] = a.Errors
	}
	for _, a := range cfg.Source.ManagedFactoryAttention(ctx) {
		w.managed[a.Project] = a
	}
	w.startup(all)
	go func() {
		defer stop()
		w.run(ctx, notices)
	}()
}

type watcher struct {
	cfg     Config
	known   map[string]api.AttentionTicket // by display ID
	pending []event
	// long is every Claim already counted as Long: one Notification each,
	// however often it stops and starts being Long.
	long map[longKey]bool
	// ciFailed is every pushed commit whose CI failed has been notified
	// and that some known Ticket is still CI failed at: one Notification
	// per commit, however many Tickets wait on it (code-central-432).
	ciFailed map[commitKey]bool
	// watcherErrors is how often each Project's Watcher of each kind had
	// gone into an error at the last look.
	watcherErrors map[watcherKey]int
	// managed is each Project's Managed Factory's count of failures and
	// crash streaks at the last look.
	managed map[string]api.ManagedFactoryAttention
}

// commitKey names one Project's pushed commit.
type commitKey struct {
	project string
	commit  string
}

// watcherKey names one Project's Watcher of one kind.
type watcherKey struct {
	kind    api.WatcherKind
	project string
}

// longKey names one Claim by its Ticket's display ID and its number.
type longKey struct {
	ticket string
	claim  int
}

func (w *watcher) run(ctx context.Context, notices <-chan events.Event) {
	tick := w.cfg.Clock.After(Tick)
	var window <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-notices:
			if !ok {
				return
			}
			w.notice(ctx, e)
		case <-tick:
			for _, t := range w.cfg.Source.Attention(ctx) {
				w.observe(t)
			}
			w.observeProjects(ctx)
			tick = w.cfg.Clock.After(Tick)
		case <-window:
			// Every notice published before the window closed is already
			// queued; take them all before sending.
			for drained := false; !drained; {
				select {
				case e := <-notices:
					w.notice(ctx, e)
				default:
					drained = true
				}
			}
			w.flush()
			window = nil
		}
		if window == nil && len(w.pending) > 0 {
			window = w.cfg.Clock.After(Window)
		}
	}
}

func (w *watcher) notice(ctx context.Context, e events.Event) {
	if e.Type == events.ProjectChanged {
		w.observeProjects(ctx)
		return
	}
	if e.Type != events.TicketChanged {
		return
	}
	if t, ok := w.cfg.Source.AttentionOf(ctx, e.Project, e.ID); ok {
		w.observe(t)
	}
}

// observe compares t with the last look at it and gathers what is new.
func (w *watcher) observe(t api.AttentionTicket) {
	was := w.known[t.ID]
	w.known[t.ID] = t
	for range t.Rounds - was.Rounds {
		w.pending = append(w.pending, event{reason: newRound, ticket: t})
	}
	for range t.FailureReports - was.FailureReports {
		w.pending = append(w.pending, event{reason: newFailure, ticket: t})
	}
	if t.SilentClaim != 0 && t.SilentClaim != was.SilentClaim {
		w.pending = append(w.pending, event{reason: silentClaim, ticket: t})
	}
	if was.CIFailedCommit != "" && t.CIFailedCommit != was.CIFailedCommit {
		// The commit is CI failed again only once every Ticket has left it.
		k := commitKey{t.Project, was.CIFailedCommit}
		stillAt := false
		for _, o := range w.known {
			stillAt = stillAt || (o.Project == k.project && o.CIFailedCommit == k.commit)
		}
		if !stillAt {
			delete(w.ciFailed, k)
		}
	}
	if k := (commitKey{t.Project, t.CIFailedCommit}); t.CIFailedCommit != "" && t.CIFailedCommit != was.CIFailedCommit && !w.ciFailed[k] {
		w.ciFailed[k] = true
		w.pending = append(w.pending, event{reason: ciFailed, ticket: t})
	}
	if k := (longKey{t.ID, t.LongClaim}); t.LongClaim != 0 && !w.long[k] {
		w.long[k] = true
		w.pending = append(w.pending, event{reason: longClaim, ticket: t})
	}
}

// observeProjects gathers what is new about each Project's Watchers and
// Managed Factory since the last look.
func (w *watcher) observeProjects(ctx context.Context) {
	for _, a := range w.cfg.Source.WatcherAttention(ctx) {
		k := watcherKey{a.Kind, a.Project}
		was := w.watcherErrors[k]
		w.watcherErrors[k] = a.Errors
		// A Watcher that has gone into an error is one event, however
		// often it has.
		if a.Errors > was {
			w.pending = append(w.pending, event{reason: watcherError, ticket: api.AttentionTicket{Project: a.Project, Title: a.LastError}, watcher: a.Kind})
		}
	}
	for _, a := range w.cfg.Source.ManagedFactoryAttention(ctx) {
		was := w.managed[a.Project]
		w.managed[a.Project] = a
		if a.Failures > was.Failures {
			w.pending = append(w.pending, event{reason: managedFactoryFailed, ticket: api.AttentionTicket{Project: a.Project, Title: a.LastFailure}})
		}
		if a.Crashing > was.Crashing {
			w.pending = append(w.pending, event{reason: managedFactoryCrashing, ticket: api.AttentionTicket{Project: a.Project, Title: a.LastCrash}})
		}
	}
}

func (w *watcher) flush() {
	if len(w.pending) == 0 {
		return
	}
	var n Notification
	if len(w.pending) == 1 {
		n = w.single(w.pending[0])
	} else {
		n = w.summary(w.pending)
	}
	w.pending = nil
	w.send(n)
}

func (w *watcher) send(n Notification) {
	if err := w.cfg.Sender.Send(n); err != nil {
		fmt.Fprintf(w.cfg.Log, "notify: %v\n", err)
	}
}

func (w *watcher) single(e event) Notification {
	switch e.reason {
	case watcherError:
		return w.aboutProject(e, fmt.Sprintf(reasons[e.reason].title, e.ticket.Project, e.watcher.Name()))
	case managedFactoryFailed, managedFactoryCrashing:
		return w.aboutProject(e, fmt.Sprintf(reasons[e.reason].title, e.ticket.Project))
	}
	id := url.QueryEscape(e.ticket.ID)
	return Notification{
		Title: fmt.Sprintf(reasons[e.reason].title, e.ticket.ID), Body: e.ticket.Title,
		URL: w.cfg.BaseURL + "/?view=inbox&ticket=" + id,
		Tag: e.ticket.ID, Path: focusPath + "&ticket=" + id,
	}
}

// aboutProject is a Notification about e's Project; a click opens the
// Project's options, a tap the Focus view.
func (w *watcher) aboutProject(e event, title string) Notification {
	return Notification{Title: title, Body: e.ticket.Title,
		URL: w.cfg.BaseURL + "/?view=project-options&project=" + url.QueryEscape(e.ticket.Project),
		Tag: e.ticket.Project, Path: focusPath}
}

func (w *watcher) summary(es []event) Notification {
	var counts [len(reasons)]int
	watchers := map[api.WatcherKind]int{}
	var projects []string
	for _, e := range es {
		counts[e.reason]++
		if e.reason == watcherError {
			watchers[e.watcher]++
		}
		projects = append(projects, e.ticket.Project)
	}
	var parts []string
	for r, words := range reasons {
		if r == int(watcherError) {
			for _, kind := range slices.Sorted(maps.Keys(watchers)) {
				name := kind.Name() + " "
				parts = append(parts, plural(watchers[kind], name+words.one, name+words.many))
			}
		} else if n := counts[r]; n > 0 {
			parts = append(parts, plural(n, words.one, words.many))
		}
	}
	return w.needsMe(strings.Join(parts, ", ") + where(projects))
}

// startup is the one summary sent at startup when Needs Me is not empty.
// Claims already Silent or Long go into it rather than each notifying.
func (w *watcher) startup(all []api.AttentionTicket) {
	var projects []string
	for _, t := range all {
		if t.NeedsMe {
			projects = append(projects, t.Project)
		}
	}
	if len(projects) == 0 {
		return
	}
	verb := " need you"
	if len(projects) == 1 {
		verb = " needs you"
	}
	w.send(w.needsMe(plural(len(projects), "Ticket", "Tickets") + verb + where(projects)))
}

// needsMe is a summary Notification; a click opens Needs Me, a tap the
// Focus view.
func (w *watcher) needsMe(body string) Notification {
	return Notification{Title: "Code Central", Body: body, URL: w.cfg.BaseURL + "/?view=inbox",
		Tag: summaryTag, Path: focusPath}
}

// where is " in acme" for one Project, else " across 3 Projects".
func where(projects []string) string {
	slices.Sort(projects)
	projects = slices.Compact(projects)
	if len(projects) == 1 {
		return " in " + projects[0]
	}
	return fmt.Sprintf(" across %d Projects", len(projects))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
