package searchindex

import (
	"fmt"
	"strconv"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// build puts every Project's records, each Project read in one View, and
// logs a line per Project and the total.
func (x *SearchIndex) build() {
	start := x.f.Clock.Now()
	var projects []domain.Project
	if err := x.f.Store.View(func(r store.Reader) error {
		projects = r.Projects()
		return nil
	}); err != nil {
		x.f.Logf("search index: %v", err)
		return
	}
	total := 0
	for _, p := range projects {
		n, err := x.buildProject(p.Key)
		if err != nil {
			x.f.Logf("search index: %s: %v", p.Key, err)
		}
		total += n
	}
	x.f.Logf("search index: %s in %s in %s", plural(total, "record"), plural(len(projects), "Project"), x.since(start))
}

// buildProject puts Project key's records and is how many it put.
func (x *SearchIndex) buildProject(key string) (int, error) {
	start := x.f.Clock.Now()
	var specs, tickets int
	err := x.f.Store.View(func(r store.Reader) error {
		ss, ts := projectDocuments(r, key)
		for _, d := range append(ss, ts...) {
			x.index.Put(d)
		}
		specs, tickets = len(ss), len(ts)
		return nil
	})
	if err != nil {
		return 0, err
	}
	x.f.Logf("search index: %s: %s (%s, %s) in %s", key, plural(specs+tickets, "record"), plural(tickets, "Ticket"), plural(specs, "Spec"), x.since(start))
	return specs + tickets, nil
}

// since is the time since start, in milliseconds.
func (x *SearchIndex) since(start time.Time) string {
	return fmt.Sprintf("%dms", x.f.Clock.Now().Sub(start).Milliseconds())
}

// plural is n things, as "4,812 records" or "1 Project".
func plural(n int, thing string) string {
	if n != 1 {
		thing += "s"
	}
	return thousands(n) + " " + thing
}

// thousands is n with a comma between each group of three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
