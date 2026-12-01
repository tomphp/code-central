package factories

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// A Factory's Heartbeat (Spec code-central-305): each running Factory
// announces itself with report_heartbeat on every poll. Code Central keeps
// the latest Heartbeat of each Factory in memory, writes it through to the
// Store's Services side for the other services sharing the Store (Spec
// code-central-1107), and works out the Factory Status from memory on
// every read.

const (
	maxHeartbeatNote       = 200
	maxHarnessName         = 50
	maxHeartbeatInterval   = 86400
	heartbeatDeadlineFloor = 90 * time.Second
	heartbeatMissed        = 3
)

// heartbeat is a Factory's latest Heartbeat.
type heartbeat struct {
	name, host string
	state      api.HeartbeatState
	note       string
	interval   int
	chat       bool
	harness    string
	managed    bool
	at         time.Time
	// limits are the Factory's Plan Limits as kept, observed_at capped
	// at receipt, and reported are them as the Factory sent them; both
	// nil when it reports none.
	limits, reported *api.PlanLimits
	// service and serviceHost are the ID and host of the Factory's
	// Reporting Service.
	service, serviceHost string
}

type heartbeatKey struct{ project, name, host string }

// heartbeats holds each Factory's latest Heartbeat, in memory, as this
// service received it or last read it from the Store.
type heartbeats struct {
	mu  sync.Mutex
	all map[heartbeatKey]heartbeat
	// seen is each Project's Factory Status as the watch last saw it.
	seen map[string]string
	// base is each Project's reported bases (code-central-394), by
	// Repository Name (Spec code-central-848).
	base map[string]map[string]api.BaseView
	// clones is each Project's reported clones, by Repository Name
	// (Spec code-central-848).
	clones map[string]map[string]api.CloneView
	// reportsAt is when each Project's base and clone reports last
	// changed, here or on the service whose reports were last read, so
	// the newest wins.
	reportsAt map[string]time.Time
	// live is each live service's host by ID, as the watch last read the
	// Store's Registrations, so Chat can name where it runs without a read.
	live map[string]string
}

// deadline is how long after h a Factory with no newer Heartbeat goes
// Offline.
func (h heartbeat) deadline() time.Duration {
	return max(heartbeatMissed*time.Duration(h.interval)*time.Second, heartbeatDeadlineFloor)
}

// status is h's status at now.
func (h heartbeat) status(now time.Time) api.FactoryStatusName {
	switch {
	case h.state == api.HeartbeatStopping, now.Sub(h.at) >= h.deadline():
		return api.FactoryOffline
	case h.state == api.HeartbeatDraining:
		return api.FactoryDraining
	}
	return api.FactoryOnline
}

// noticed says whether h, replacing prev (seen says whether there was
// one), changes what the human sees at now: so the Project's notice goes
// out. A steady Factory's Heartbeat changes nothing.
func noticed(prev heartbeat, seen bool, h heartbeat, now time.Time) bool {
	return !seen || prev.status(now) != h.status(now) || prev.note != h.note || prev.chat != h.chat || prev.harness != h.harness || prev.managed != h.managed ||
		prev.service != h.service || !sameLimits(prev.limits, h.limits)
}

// view is project's Factory Status at now.
func (hs *heartbeats) view(project, self string, now time.Time) api.FactoryStatusView {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var latest heartbeatKey // the Factory whose Plan Limits v holds
	v := api.FactoryStatusView{Status: api.FactoryOffline, Factories: []api.FactoryView{}}
	for k, h := range hs.all {
		if k.project != project {
			continue
		}
		s := h.status(now)
		var reportsTo string
		if h.service != self {
			reportsTo = h.serviceHost
		}
		v.Factories = append(v.Factories, api.FactoryView{Name: h.name, Host: h.host, Status: s, Note: h.note, LastHeartbeat: h.at,
			IntervalSeconds: h.interval, Chat: h.chat, HarnessName: h.harness, Managed: h.managed, ReportsTo: reportsTo})
		switch {
		case s == api.FactoryOnline, s == api.FactoryDraining && v.Status == api.FactoryOffline:
			v.Status = s
		}
		if s != api.FactoryOffline && h.limits != nil && (v.PlanLimits == nil || newerLimits(*h.limits, k, *v.PlanLimits, latest)) {
			v.PlanLimits, latest = h.limits, k
		}
	}
	// The Home Repository's, named by the Project Key.
	v.Base = hs.baseView(project, project, now)
	slices.SortFunc(v.Factories, func(a, b api.FactoryView) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Host, b.Host)
	})
	return v
}

// ReportHeartbeat is the Factory's report_heartbeat. The Heartbeat replaces
// the earlier one of the same factory and host, in memory and then in the
// Store, with this service as its Reporting Service; a Store it can't
// write to is logged, and the Heartbeat still counts here. It sends the
// Project's notice only when a Factory is new or what the human sees of it
// changed, so a steady Factory doesn't make the UI refetch each poll.
//
// It returns the Project's view, built with view, from before the report
// and after it, and when the report was received.
func (c *Factories) ReportHeartbeat(_ context.Context, key string, in api.ReportHeartbeatInput, view func(domain.Project) api.ProjectView) (before, after api.ProjectView, now time.Time, err error) {
	name, host := strings.TrimSpace(in.Factory), strings.TrimSpace(in.Host)
	switch {
	case name == "":
		return before, after, now, api.InvalidField("factory", "factory is required: the Factory's name")
	case host == "":
		return before, after, now, api.InvalidField("host", "host is required: the machine the Factory runs on")
	case !slices.Contains([]api.HeartbeatState{api.HeartbeatOnline, api.HeartbeatDraining, api.HeartbeatStopping}, in.State):
		return before, after, now, api.InvalidField("state", "state is one of online, draining, stopping, not %q", in.State)
	case in.IntervalSeconds < 1 || in.IntervalSeconds > maxHeartbeatInterval:
		return before, after, now, api.InvalidField("interval_seconds", "interval_seconds is from 1 to %d, not %d", maxHeartbeatInterval, in.IntervalSeconds)
	}
	reported, err := checkPlanLimits(in.PlanLimits)
	if err != nil {
		return before, after, now, err
	}
	note := trimmedTo(in.Note, maxHeartbeatNote)
	var project domain.Project
	if err := c.f.Store.View(func(r store.Reader) error {
		if err := foundation.Writable(r, key); err != nil {
			return err
		}
		project, _ = r.Project(key)
		before = view(project)
		return nil
	}); err != nil {
		return before, after, now, err
	}
	now = c.f.Now()
	k := heartbeatKey{key, name, host}
	h := heartbeat{name: name, host: host, state: in.State, note: note, interval: in.IntervalSeconds, chat: in.Chat, harness: trimmedTo(in.HarnessName, maxHarnessName), managed: in.Managed, at: now, reported: reported,
		service: c.f.Service().ID, serviceHost: c.f.Service().Host}
	hs := c.heartbeats
	hs.mu.Lock()
	prev, seen := hs.all[k]
	h.limits = keptLimits(prev, reported, now)
	hs.all[k] = h
	cleared := !seen || prev.status(now) == api.FactoryOffline || in.State == api.HeartbeatStopping
	if cleared {
		// A Factory that is new, back from a lapse or stopping holds
		// no base or clone report of its own to trust.
		delete(hs.base, key)
		delete(hs.clones, key)
		hs.reportsAt[key] = now
	}
	hs.mu.Unlock()
	c.recordHeartbeat(k, h)
	if cleared {
		c.recordReports(key)
	}
	if noticed(prev, seen, h, now) {
		c.f.Events.Publish(events.Event{Type: events.ProjectChanged, Project: key})
	}
	c.chatAfterHeartbeat(key)
	return before, view(project), now, nil
}

// WatchFactoryStatus is the background ticker behind Going Offline with no
// write. On each tick it reads every ping (see refreshPings), Heartbeat and
// Factory report from the Store, so it sees those other services received
// (see refreshFactories), then compares every Project's Factory Status,
// combined and per Factory, with what it saw last time and
// calls changed(project) for each Project that differs, or whose Factories
// another service changed, so live views refetch. It also settles each
// Conversation (see settleChat), which sends its own chat.changed. The
// time comes from the injected clock, not the tick; serve ticks every 10s.
// It returns when ctx ends.
func (c *Factories) WatchFactoryStatus(ctx context.Context, ticks <-chan time.Time, changed func(project string)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			c.RefreshPings()
			refreshed := c.refreshFactories()
			for _, p := range c.factoryStatusChanges() {
				if !slices.Contains(refreshed, p) {
					refreshed = append(refreshed, p)
				}
			}
			for _, p := range refreshed {
				changed(p)
			}
			c.watchChats()
			c.pruneTranscriptHolders()
		}
	}
}

// factoryStatusChanges returns the Projects whose Factory Status changed
// since the last call, and remembers the new ones.
func (c *Factories) factoryStatusChanges() []string {
	now := c.f.Clock.Now()
	var keys []string
	c.f.Store.View(func(r store.Reader) error {
		for _, p := range r.Projects() {
			keys = append(keys, p.Key)
		}
		return nil
	})
	hs := c.heartbeats
	var out []string
	for _, key := range keys {
		v := c.FactoryStatus(key, now)
		sig := string(v.Status)
		if v.Base != nil {
			sig += "\x00base\x00" + string(v.Base.State)
		}
		if v.PlanLimits != nil {
			sig += "\x00plan_limits"
		}
		for _, f := range v.Factories {
			sig += "\x00" + f.Name + "\x00" + f.Host + "\x00" + string(f.Status)
		}
		hs.mu.Lock()
		prev, ok := hs.seen[key]
		if !ok {
			prev = string(api.FactoryOffline) // a Project with no Factories
		}
		hs.seen[key] = sig
		hs.mu.Unlock()
		if sig != prev {
			out = append(out, key)
		}
	}
	return out
}

func trimmedTo(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max]))
	}
	return s
}
