package searchindex

// The Indexer: each Change the Store delivers, this service's or another's
// on a Shared Store, is queued in its Project's pending set and re-read by
// one worker, so a write never waits on the Search Index. The start-up
// build reads every Project, Archived ones too, while the Changes queue.

import (
	"strconv"
	"strings"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/search"
	"github.com/tomoram/code-central/store"
)

// record is a Spec or Ticket a Change names, or wholeProject.
type record struct {
	kind   search.Kind
	number int
}

// wholeProject stands for every record in its Project: a project.changed
// that reaches the Indexer comes from a write of many records, a new
// Project or a Shared Store's missed notices.
var wholeProject = record{}

// indexed are the kinds of record each Change type that names one names.
var indexed = map[string]search.Kind{events.TicketChanged: search.Ticket, events.SpecChanged: search.Spec}

// Changed queues the records ch names to be re-read, and returns at once;
// any other Change is no text the Search Index holds.
func (x *SearchIndex) Changed(ch store.Change) {
	rec, ok := changedRecord(ch)
	if !ok {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.pending[ch.Project] == nil {
		x.pending[ch.Project] = map[record]bool{}
	}
	x.pending[ch.Project][rec] = true
	if x.isBuilt() {
		x.startDraining()
	}
}

func changedRecord(ch store.Change) (record, bool) {
	if ch.Type == events.ProjectChanged {
		return wholeProject, true
	}
	kind, ok := indexed[ch.Type]
	if !ok {
		return record{}, false
	}
	digits, ok := strings.CutPrefix(ch.ID, ch.Project+"-")
	n, err := strconv.Atoi(digits)
	return record{kind, n}, ok && err == nil
}

// Build starts the start-up build in the background: every Project's
// records are put, then the Changes queued meanwhile are re-read. Only
// the first call builds.
func (x *SearchIndex) Build() {
	x.building.Do(func() { go x.buildThenDrain() })
}

func (x *SearchIndex) buildThenDrain() {
	x.build()
	close(x.built)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.startDraining()
	x.settled.Broadcast()
}

// Settle waits until the build is done and every Change delivered so far
// is in the Search Index, so a test reads its own writes.
func (x *SearchIndex) Settle() {
	x.mu.Lock()
	defer x.mu.Unlock()
	for !x.isBuilt() || x.draining || len(x.pending) > 0 {
		x.settled.Wait()
	}
}

func (x *SearchIndex) isBuilt() bool {
	select {
	case <-x.built:
		return true
	default:
		return false
	}
}

// startDraining starts the worker, unless it runs or nothing is pending;
// x.mu is held.
func (x *SearchIndex) startDraining() {
	if x.draining || len(x.pending) == 0 {
		return
	}
	x.draining = true
	go x.drain()
}

// drain re-reads each Project's pending records until none are left.
func (x *SearchIndex) drain() {
	for {
		x.mu.Lock()
		key, records := "", map[record]bool(nil)
		for key, records = range x.pending {
			break
		}
		if records == nil {
			x.draining = false
			x.settled.Broadcast()
			x.mu.Unlock()
			return
		}
		delete(x.pending, key)
		x.mu.Unlock()
		x.reindex(key, records)
	}
}

// reindex re-reads records of Project key and puts them. A Ticket's Spec
// is put too, since whether it is finished follows its Tickets; a Spec's
// Tickets are put too, since each carries its title.
func (x *SearchIndex) reindex(key string, records map[record]bool) {
	var docs []search.Document
	err := x.f.Store.View(func(r store.Reader) error {
		docs = nil
		if records[wholeProject] {
			specs, tickets := projectDocuments(r, key)
			docs = append(specs, tickets...)
			return nil
		}
		for rec := range records {
			if rec.kind == search.Ticket {
				docs = append(docs, ticketDocuments(r, key, rec.number)...)
			} else {
				docs = append(docs, specDocuments(r, key, rec.number)...)
			}
		}
		return nil
	})
	if err != nil {
		x.f.Logf("search index: %s: %v", key, err)
		return
	}
	for _, d := range docs {
		x.index.Put(d)
	}
}

// ticketDocuments are Ticket n's Document and its Spec's.
func ticketDocuments(r store.Reader, key string, n int) []search.Document {
	t, ok := r.Ticket(key, n, textParts...)
	if !ok {
		return nil
	}
	s, _ := r.Spec(key, t.Spec)
	siblings := r.FindTickets(key, store.TicketFilter{Spec: []int{t.Spec}})
	return []search.Document{ticketDocument(key, t, s), specDocument(key, s, siblings)}
}

// specDocuments are Spec n's Document and its Tickets'.
func specDocuments(r store.Reader, key string, n int) []search.Document {
	s, ok := r.Spec(key, n)
	if !ok {
		return nil
	}
	tickets := r.FindTickets(key, store.TicketFilter{Spec: []int{n}, Parts: textParts})
	docs := []search.Document{specDocument(key, s, tickets)}
	for _, t := range tickets {
		docs = append(docs, ticketDocument(key, t, s))
	}
	return docs
}

// projectDocuments are every Spec's and Ticket's Document in Project key.
func projectDocuments(r store.Reader, key string) (specs, tickets []search.Document) {
	all := r.FindTickets(key, store.TicketFilter{Parts: textParts})
	bySpec := map[int][]domain.Ticket{}
	for _, t := range all {
		bySpec[t.Spec] = append(bySpec[t.Spec], t)
	}
	for _, s := range r.FindSpecs(key, store.SpecFilter{}) {
		specs = append(specs, specDocument(key, s, bySpec[s.Number]))
		for _, t := range bySpec[s.Number] {
			tickets = append(tickets, ticketDocument(key, t, s))
		}
	}
	return specs, tickets
}
