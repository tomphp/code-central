package core

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// CI failed (code-central-261): an Accepted Ticket whose CI result is
// failed waits on the human in Needs Me, in its commit's CI item, until
// they choose one of the failure options. Land anyway, the human's
// land_anyway, accepts the failed CI result, and the Factory lands every
// Ticket the item lists on its next poll. Re-run failed jobs, the human's
// rerun_ci (code-central-265), asks the CI Watcher to re-run the failed
// runs, and the listed Tickets wait on CI again. Each is named on one
// listed Ticket and recorded once on the Project for the commit
// (code-central-432).

// offersCIFailureOptions reports whether t's first CI item offers it a
// failure option: t is CI failed or CI cancelled.
func (e *evaluation) offersCIFailureOptions(t domain.Ticket) bool {
	it, ok := e.itemOf(t)
	return ok && len(e.itemOptions(t, it).Offered()) > 0
}

// acceptFailedCI records on p the human's acceptance of the failed CI
// result of commit, in the Repository record names, at now, as Land
// anyway does.
func acceptFailedCI(p *domain.Project, record, commit string, now time.Time) {
	ci.Respond(p, record, commit, func(res *domain.CIResponse) { res.LandAnyway = now })
}

// itemRepository is the Repository Name of t's CI item an op acts on:
// given, which must name one of the Project's Repositories, or with none
// given, that of t's only CI item, the Home Repository when it has none.
// A Ticket with CI items in several Repositories needs one given.
func itemRepository(e *evaluation, t domain.Ticket, given string) (string, error) {
	if strings.TrimSpace(given) != "" {
		return repositoryOf(e.p, "repository", given)
	}
	items := e.itemsOf(t)
	switch len(items) {
	case 0:
		return e.p.Key, nil
	case 1:
		return items[0].Repository, nil
	}
	var names []string
	for _, it := range items {
		names = append(names, it.Repository)
	}
	return "", api.InvalidField("repository", "%s has CI items in %s: name the Repository whose item to act on", domain.DisplayID(e.p.Key, t.Number), strings.Join(names, " and "))
}

// respondCI is the human's op, land_anyway, rerun_ci or new_fix_ticket,
// on the Ticket named, in the Repository given, as op's value there has
// it: while op is Chosen for an Accepted Ticket, choosing it again
// changes nothing; while it isn't Offered, it fails with op's Refusal;
// otherwise record records the response on the Project for the Ticket's
// latest pushed commit there, from its answers there, so it acts on
// every Ticket the item lists, each of which gets a change notice, and on
// that Repository only. The value, the item and the answers are the
// Project's evaluation's before the response.
func (c *Core) respondCI(ctx context.Context, key string, op api.CIFailureOption, in api.CIResponseInput, record func(p *domain.Project, rc *ci.RepositoryAnswers)) (api.Written[api.TicketView], error) {
	return recordCIFact(ctx, c, key, ciResponseFact{op: op, in: in, record: record})
}

// ciResponseFact is a CI response as a CI fact. It tells every Ticket the
// CI item lists, the named Ticket included: only the Project is written.
// It doesn't sweep: it runs under the Project's Auto-fix lock, which the
// sweep takes, and Land anyway, a Re-run request and a recorded Fix
// Ticket each leave the item out of Auto-fix.
type ciResponseFact struct {
	op     api.CIFailureOption
	in     api.CIResponseInput
	record func(p *domain.Project, rc *ci.RepositoryAnswers)
}

func (ciResponseFact) sweeps() bool { return false }

func (f ciResponseFact) write(c *Core, w store.Writer, key string) (api.Written[api.TicketView], []int, error) {
	none := api.Written[api.TicketView]{}
	if err := foundation.Writable(w, key); err != nil {
		return none, nil, err
	}
	// Its view is the result, so it is read whole.
	t, err := foundation.ResolveTicket(w, key, string(f.op), "ticket", f.in.Ticket, whole...)
	if err != nil {
		return none, nil, err
	}
	p, _ := w.Project(key)
	// With full the before view isn't compared, so it isn't built.
	var before api.TicketView
	if !f.in.Full {
		before = c.ticketView(w, key, t)
	}
	e := c.evaluate(w, p)
	name, err := itemRepository(e, t, f.in.Repository)
	if err != nil {
		return none, nil, err
	}
	option := e.ciOptions(t, name)[f.op]
	if option.Chosen && t.State == domain.Accepted {
		v, err := acknowledge(before, c.ticketView(w, key, t), f.in.Full)
		return v, nil, err
	}
	if !option.Offered {
		return none, nil, &api.Error{Code: api.ActionNotAllowed, Message: option.Refusal}
	}
	it, _ := e.itemIn(t, name)
	var listed []int
	for _, o := range it.Tickets {
		listed = append(listed, o.Number)
	}
	f.record(&p, e.projectCI().Ticket(t).In(name))
	if err := w.PutProject(p); err != nil {
		return none, nil, err
	}
	v, err := acknowledge(before, c.ticketView(w, key, t), f.in.Full)
	return v, listed, err
}

// inRepository is " in <name>" while p has more than one Repository, for
// a message about the Repository name; "" otherwise.
func inRepository(p domain.Project, name string) string {
	if severalRepositories(p) {
		return " in " + name
	}
	return ""
}

// LandAnyway is the human's land_anyway(ticket, repository?): it accepts
// the failed CI result of an Accepted Ticket's latest pushed commit in
// the Repository, recorded once on the Project for that commit, so the
// Factory lands every Ticket its CI item lists in that Repository on its
// next poll. A newer pushed commit has its own CI result, which it
// doesn't cover. Choosing it again changes nothing.
func (c *Core) LandAnyway(ctx context.Context, key string, in api.CIResponseInput) (api.Written[api.TicketView], error) {
	if err := foundation.HumanOnly(ctx, "land_anyway"); err != nil {
		return api.Written[api.TicketView]{}, err
	}
	// Not between an Auto-fix sweep's read and its fix Ticket's response.
	defer c.lockAutoFix(key)()
	return c.respondCI(ctx, key, api.OptionLandAnyway, in, func(p *domain.Project, rc *ci.RepositoryAnswers) {
		acceptFailedCI(p, rc.Record, rc.Latest.Commit, c.now())
	})
}

// RerunCI is the human's rerun_ci(ticket, repository?): a Re-run request
// for each run that failed on a CI failed Ticket's latest pushed commit
// in the Repository, at its latest attempt, recorded once on the Project
// for that commit in place of any earlier request, so every Ticket its CI
// item lists waits on it. Their CI result there reads running until the
// CI Watcher, which re-runs the runs' failed jobs once, reports each
// run's new attempt, which answers the request, or the request lapses.
// Asking again while it waits changes nothing.
func (c *Core) RerunCI(ctx context.Context, key string, in api.CIResponseInput) (api.Written[api.TicketView], error) {
	if err := foundation.HumanOnly(ctx, "rerun_ci"); err != nil {
		return api.Written[api.TicketView]{}, err
	}
	// Not between an Auto-fix sweep's read and its fix Ticket's response.
	defer c.lockAutoFix(key)()
	return c.respondCI(ctx, key, api.OptionRerunCI, in, func(p *domain.Project, rc *ci.RepositoryAnswers) {
		requestRerun(p, rc.Record, rc.Latest.Commit, rc.Runs, c.now())
	})
}

// requestRerun records on p a Re-run request for each of commit's
// rerunnable runs, in the Repository record names, in place of any
// earlier request.
func requestRerun(p *domain.Project, record, commit string, runs []domain.CIRun, now time.Time) {
	ci.Respond(p, record, commit, func(res *domain.CIResponse) {
		res.Reruns = nil
		for _, run := range ci.RerunnableRuns(commit, runs) {
			res.Reruns = append(res.Reruns, domain.CIRunAttempt{ID: run.ID, Attempt: run.Attempt})
		}
		slices.SortFunc(res.Reruns, func(a, b domain.CIRunAttempt) int { return cmp.Compare(a.ID, b.ID) })
		res.Rerun = now
	})
}

// NewFixTicket is the human's new_fix_ticket(ticket, note): it opens a
// Ready Ticket on the Project's CI Fixes Spec, created on first use as a
// Long-lived Spec, its description the note, and stores it once on the
// failed Ticket's pushed commit's response. It doesn't accept the failed
// CI result: every Ticket the item lists stays Accepted, and lands when a
// later commit passes CI. The item is left out of Needs Me while the fix
// Ticket is neither Done nor Cancelled, and returns if it is Cancelled
// while the commit is still failing. A comment on the named Ticket names
// the fix Ticket. Under Merge + Push the failed work is already on the
// remote's base, so the fix Ticket fixes it forward. It opens the fix
// Ticket with openFixTicket. Its result is the fix Ticket's create
// Acknowledgement.
func (c *Core) NewFixTicket(ctx context.Context, key string, in api.NewFixTicketInput) (api.Written[api.TicketView], error) {
	if err := foundation.HumanOnly(ctx, "new_fix_ticket"); err != nil {
		return api.Written[api.TicketView]{}, err
	}
	if strings.TrimSpace(in.Note) == "" {
		return api.Written[api.TicketView]{}, api.InvalidField("note", "a fix Ticket needs a note saying what failed, such as the failed CI run's link and its failed jobs")
	}
	if v, handled, err := c.newSpecFixTicket(ctx, key, in); handled {
		return v, err
	}
	// One fix Ticket per commit: an Auto-fix sweep can't open its own
	// between this check and the response.
	defer c.lockAutoFix(key)()
	var failed domain.Ticket
	// name is the failed item's Repository.
	var name string
	err := c.store.View(func(r store.Reader) error {
		if err := foundation.Writable(r, key); err != nil {
			return err
		}
		t, err := foundation.ResolveTicket(r, key, "new_fix_ticket", "ticket", in.Ticket)
		if err != nil {
			return err
		}
		p, _ := r.Project(key)
		e := c.evaluate(r, p)
		if name, err = itemRepository(e, t, in.Repository); err != nil {
			return err
		}
		if option := e.ciOptions(t, name)[api.OptionNewFixTicket]; !option.Offered {
			return &api.Error{Code: api.ActionNotAllowed, Message: option.Refusal}
		}
		failed = t
		return nil
	})
	if err != nil {
		return api.Written[api.TicketView]{}, err
	}
	return c.openFixTicket(ctx, key, fixOpening{failed: failed, name: name, body: in.Note, full: in.Full})
}

// fixTicketDescription is a fix Ticket's description: the header naming
// the failed Ticket and where, then body, which is the Run summary and the
// Fix instructions, as the human edited them or as Auto-fix wrote them.
func fixTicketDescription(id, where, body string) string {
	return fmt.Sprintf("%s's CI failed%s: fix the failure forward, on top of its work in the base. It stays Accepted, and lands when a later commit passes CI.\n\n%s", id, where, body)
}

// fixOpening is what openFixTicket takes: the failed Ticket, its CI item's
// Repository name, the Fix Ticket's body and, when Auto-fix opens it, its
// mark. opened is a Fix Ticket already opened, 0 for none.
type fixOpening struct {
	failed domain.Ticket
	name   string
	body   string
	mark   *domain.AutoFixMark
	opened int
	full   bool
}

// openFixTicket opens a Fix Ticket for o's CI failure, for New fix Ticket
// and Auto-fix alike, in four writes:
//
//  1. the Project's CI Fixes Spec, created as a Long-lived Spec on first
//     use;
//  2. the Ready Fix Ticket on it, its description o's body after the
//     header, carrying o's mark;
//  3. the Fix Ticket recorded on the response of the failed Ticket's
//     pushed commit in o's Repository, a CI response fact, so every
//     Ticket the item lists is told;
//  4. a comment on the failed Ticket naming the Fix Ticket, as ctx's
//     Actor.
//
// A store update writes one record, so they are written in that order:
// nothing names a record that doesn't exist yet. Given o.opened, it starts
// at step 3: Auto-fix's recovery of a Fix Ticket a crash left unrecorded.
// Its result is the Fix Ticket's create Acknowledgement, none when it
// starts at step 3.
func (c *Core) openFixTicket(ctx context.Context, key string, o fixOpening) (api.Written[api.TicketView], error) {
	var v api.Written[api.TicketView]
	fix := o.opened
	if fix == 0 {
		var err error
		if v, fix, err = c.putFixTicket(key, o); err != nil {
			return api.Written[api.TicketView]{}, err
		}
	}
	ref := api.Ref(domain.DisplayID(key, o.failed.Number))
	_, err := c.respondCI(ctx, key, api.OptionNewFixTicket, api.CIResponseInput{Ticket: ref, Repository: o.name, Full: true}, func(p *domain.Project, rc *ci.RepositoryAnswers) {
		ci.Respond(p, rc.Record, rc.Latest.Commit, func(res *domain.CIResponse) { res.FixTicket = fix })
	})
	if err != nil {
		return api.Written[api.TicketView]{}, err
	}
	_, err = c.updateTicketIn(key, "new_fix_ticket", ref, true, func(_ store.Reader, t *domain.Ticket) (bool, error) {
		addComment(t, api.ActorOf(ctx), c.now(), 0, fmt.Sprintf("New fix Ticket: %s fixes this CI failure forward; %s stays Accepted and lands when a later commit passes CI.", domain.DisplayID(key, fix), domain.DisplayID(key, t.Number)))
		return true, nil
	})
	if err != nil {
		return api.Written[api.TicketView]{}, err
	}
	return v, nil
}

// putFixTicket is openFixTicket's steps 1 and 2: the CI Fixes Spec, then
// the Fix Ticket on it, with its create Acknowledgement and number.
func (c *Core) putFixTicket(key string, o fixOpening) (api.Written[api.TicketView], int, error) {
	spec, err := c.projectSpecNumber(key, ciFixesSpec)
	if err != nil {
		return api.Written[api.TicketView]{}, 0, err
	}
	var v api.Written[api.TicketView]
	var fix int
	err = c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		now, id, where := c.now(), domain.DisplayID(key, o.failed.Number), inRepository(p, o.name)
		f := domain.Ticket{
			Number: w.NextNumber(key), Title: fmt.Sprintf("Fix the CI failure of %s%s: %s", id, where, o.failed.Title), State: domain.Ready, Spec: spec,
			Created: now, Updated: now,
			Description: fixTicketDescription(id, where, o.body), AutoFix: o.mark,
		}
		if err := whole.put(w, key, &f); err != nil {
			return err
		}
		fix = f.Number
		v, err = acknowledgeCreate(c.ticketView(w, key, domain.Ticket{}), c.ticketView(w, key, f), o.full)
		return err
	})
	return v, fix, err
}

// ciFixesSpecBody is the CI Fixes Spec's body.
const ciFixesSpecBody = "This Spec holds the fix Tickets the human opens with New fix Ticket, or Auto-fix opens, when a commit's CI failed. " +
	"Each fixes its failure forward, and the Tickets waiting on that commit land when a later commit passes CI.\n"
