// The golden-query table: what any Index must find for each query over
// the corpus.

package search_test

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/tomoram/code-central/search"
)

// golden is one row of the golden-query table: a query, its filters, and
// what a caller must see in the Hits.
type golden struct {
	name    string
	query   string
	limit   int
	filters search.Filters
	// first must rank first, an Exact Hit when exact is set and a text
	// match otherwise, with field as its best field when field is set.
	first string
	exact bool
	field string
	// order must lead the Hits in this order; top3 must each be among
	// the first three; absent must not appear at all.
	order  []string
	top3   []string
	absent []string
	// count is the number of Hits, when not zero; none wants no Hits.
	count int
	none  bool
	check func(t *testing.T, hits []search.Hit)
}

func TestTheInMemoryIndexPassesTheGoldenQueries(t *testing.T) {
	runGoldenQueries(t, func() search.Index { return search.NewMemory() })
}

// runGoldenQueries runs every golden row, and the checks of Put, against
// an Index that newIndex makes, so any implementation of search.Index
// runs the same table.
func runGoldenQueries(t *testing.T, newIndex func() search.Index) {
	index := newIndex()
	for _, doc := range corpus() {
		index.Put(doc)
	}
	for _, row := range goldenRows() {
		t.Run(row.name, func(t *testing.T) {
			hits := index.Search(project, search.Query{Text: row.query, Limit: row.limit}, row.filters)
			row.verify(t, hits)
		})
	}

	t.Run("put replaces the record with the same project and id", func(t *testing.T) {
		index := newIndex()
		index.Put(ticket(1, "Ready", "Alpaca shearing", spec1387))
		index.Put(ticket(1, "Done", "Llama shearing", spec1387))
		golden{query: "alpaca", none: true}.verify(t, index.Search(project, search.Query{Text: "alpaca"}, search.Filters{}))
		hits := index.Search(project, search.Query{Text: "shearing"}, search.Filters{})
		golden{first: "code-central-1", count: 1}.verify(t, hits)
		if hits[0].Title != "Llama shearing" || !hits[0].Finished {
			t.Errorf("hit = %+v, want the second put", hits[0])
		}
	})

	t.Run("put and search may run at once", func(t *testing.T) {
		index := newIndex()
		var wg sync.WaitGroup
		for n := range 50 {
			wg.Go(func() { index.Put(ticket(n, "Ready", "Concurrent capybara", spec1387)) })
			wg.Go(func() { index.Search(project, search.Query{Text: "capybara"}, search.Filters{}) })
		}
		wg.Wait()
		golden{count: 50}.verify(t, index.Search(project, search.Query{Text: "capybara", Limit: 100}, search.Filters{}))
	})
}

func (row golden) verify(t *testing.T, hits []search.Hit) {
	t.Helper()
	ids := hitIDs(hits)
	if row.none && len(hits) > 0 {
		t.Fatalf("hits = %v, want none", ids)
	}
	if row.first != "" {
		if len(hits) == 0 || hits[0].ID != row.first {
			t.Fatalf("hits = %v, want %s first", ids, row.first)
		}
		if hits[0].Exact != row.exact {
			t.Errorf("first hit exact = %v, want %v", hits[0].Exact, row.exact)
		}
		if row.field != "" && hits[0].Field != row.field {
			t.Errorf("first hit field = %q, want %q", hits[0].Field, row.field)
		}
	}
	if len(row.order) > 0 && (len(ids) < len(row.order) || !slices.Equal(ids[:len(row.order)], row.order)) {
		t.Errorf("hits = %v, want them to start %v", ids, row.order)
	}
	for _, id := range row.top3 {
		if i := slices.Index(ids, id); i < 0 || i > 2 {
			t.Errorf("hits = %v, want %s in the top 3", ids, id)
		}
	}
	for _, id := range row.absent {
		if slices.Contains(ids, id) {
			t.Errorf("hits = %v, want no %s", ids, id)
		}
	}
	if row.count != 0 && len(hits) != row.count {
		t.Errorf("%d hits, want %d", len(hits), row.count)
	}
	if row.check != nil {
		row.check(t, hits)
	}
}

func hitIDs(hits []search.Hit) []string {
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids
}

func goldenRows() []golden {
	return []golden{
		{name: "a bare number is an exact id", query: "1388", first: "code-central-1388", exact: true, field: search.FieldID},
		{name: "a hashed number is an exact id", query: " #1388 ", first: "code-central-1388", exact: true},
		{name: "a full id in any case is an exact id", query: "CODE-CENTRAL-1388", first: "code-central-1388", exact: true},
		{name: "an exact id for a finished record beats an open one with its number in the text", query: "1388",
			order: []string{"code-central-1388", "code-central-1400"}},
		{name: "a spec is found by its number", query: "1387", first: "code-central-1387", exact: true},
		{name: "a full id of another project gives that record", query: "OTHER-42", first: "other-42", exact: true},
		{name: "a number with no record is searched as text", query: "9999", first: "code-central-1421", exact: false},
		{name: "an unknown prefix is searched as text", query: "nowhere-1388", first: "code-central-1400", exact: false},
		{name: "a partial number is searched as a word", query: "138", top3: []string{"code-central-1420"}, check: noExactHit},
		{name: "an exact title ranks first, open work then the higher number", query: "  FLAKY LOGIN TEST ",
			first: "code-central-1411", exact: true, field: search.FieldTitle,
			order: []string{"code-central-1411", "code-central-1410", "code-central-1412", "code-central-1413"},
			check: func(t *testing.T, hits []search.Hit) {
				if !hits[2].Exact || hits[3].Exact {
					t.Errorf("exact = %v, %v; want only the exact titles exact", hits[2].Exact, hits[3].Exact)
				}
			}},
		{name: "the last word is a prefix", query: "authenti", first: "code-central-1430", field: search.FieldTitle},
		{name: "the last word is a prefix before punctuation", query: "authenti.", first: "code-central-1430"},
		{name: "a typo deleting a letter matches", query: "authentcation ", first: "code-central-1430"},
		{name: "a typo inserting a letter matches", query: "authentiication ", first: "code-central-1430"},
		{name: "a typo changing a letter matches", query: "authentixation ", first: "code-central-1430"},
		{name: "a typo swapping two letters matches", query: "authetnication ", first: "code-central-1430"},
		{name: "two edits are not a typo", query: "authetnixation ", none: true},
		{name: "a number never matches a typo", query: "10002 ", none: true},
		{name: "a typo scores below an exact match", query: "scheduler ",
			first: "code-central-1431", top3: []string{"code-central-1432"}},
		{name: "a short word never matches a typo", query: "bugz", none: true},
		{name: "a stem matches its other forms", query: "overheating ",
			top3: []string{"code-central-1440", "code-central-1441"}},
		{name: "a phrase matches its words in order within one field", query: `"Token refresh failed"`,
			first: "code-central-1450", field: search.FieldComment, count: 1},
		{name: "a phrase's last word is not a prefix", query: `"token refres"`, none: true},
		{name: "a phrase's words do not match typos", query: `"tokne refresh"`, none: true},
		{name: "a word only in a comment matches", query: "kangaroo", first: "code-central-1460", field: search.FieldComment},
		{name: "a word only in a round's answer matches", query: "quokka", first: "code-central-1461", field: search.FieldRound},
		{name: "a word only in a failure report matches", query: "segfault", first: "code-central-1462", field: search.FieldFailureReport},
		{name: "a title outranks a body, and a body a comment", query: "wombat ",
			order: []string{"code-central-1470", "code-central-1471", "code-central-1472"}},
		{name: "a description outranks a round's answer and a failure report", query: "bilby ",
			order: []string{"code-central-1473", "code-central-1474"}, top3: []string{"code-central-1475"}, count: 3},
		{name: "open work ranks a little above finished", query: "platypus ",
			order: []string{"code-central-1480", "code-central-1481"}},
		{name: "a finished title outranks an open comment", query: "numbat ",
			order: []string{"code-central-1483", "code-central-1484"}},
		{name: "the kind filter keeps specs", query: "wombat ", filters: search.Filters{Kind: search.Spec},
			first: "code-central-1471", count: 1},
		{name: "the kind filter keeps tickets", query: "wombat ", filters: search.Filters{Kind: search.Ticket},
			absent: []string{"code-central-1471"}},
		{name: "the state filter keeps tickets in those states", query: "flaky ",
			filters: search.Filters{States: []string{"In Progress"}}, first: "code-central-1411", count: 1},
		{name: "the state filter keeps only tickets", query: "wombat ", filters: search.Filters{States: []string{"Ready"}},
			order: []string{"code-central-1470", "code-central-1472"}, count: 2},
		{name: "the labels filter keeps records with all of them", query: "lemur ",
			filters: search.Filters{Labels: []string{"ui", "bug"}}, first: "code-central-1490", count: 1},
		{name: "the finished filter keeps finished work", query: "platypus ",
			filters: search.Filters{Finished: ptr(true)}, first: "code-central-1481", count: 1},
		{name: "the finished filter keeps open work", query: "platypus ",
			filters: search.Filters{Finished: ptr(false)}, first: "code-central-1480", count: 1},
		{name: "the filters apply to an exact id", query: "1388",
			filters: search.Filters{Finished: ptr(false)}, absent: []string{"code-central-1388"}},
		{name: "the filters apply to an exact title", query: "flaky login test",
			filters: search.Filters{Kind: search.Spec}, none: true},
		{name: "a record is one hit however many fields match", query: "echidna ", count: 1},
		{name: "twenty hits by default", query: "batch ", count: search.DefaultLimit},
		{name: "the limit caps the hits", query: "batch ", limit: 5, count: 5},
		{name: "the limit is at most a hundred", query: "batch ", limit: 500, count: search.MaxLimit},
		{name: "an empty query finds nothing", query: "", none: true},
		{name: "a blank query finds nothing", query: `   " "  `, none: true},
		{name: "a hit carries its record", query: "1388", check: func(t *testing.T, hits []search.Hit) {
			want := search.Hit{
				Kind: search.Ticket, ID: "code-central-1388", Number: 1388, Title: "Search palette opens from the header",
				State: "Done", Finished: true, SpecID: "code-central-1387", SpecTitle: "Search Tickets and Specs",
				Exact: true, Field: search.FieldID, Snippet: []search.Segment{{Text: "Search palette opens from the header"}},
			}
			if !reflect.DeepEqual(hits[0], want) {
				t.Errorf("hit = %+v, want %+v", hits[0], want)
			}
		}},
		{name: "another project's words are not searched", query: "rotate keys", none: true},
		{name: "a title match's snippet is the title", query: "migrate schedule", first: "code-central-1431",
			field: search.FieldTitle, check: snippetIs(
				search.Segment{Text: "Migrate", Match: true}, search.Segment{Text: " the "}, search.Segment{Text: "scheduler", Match: true})},
		{name: "a snippet is whole words around the match", query: "pelican", first: "code-central-1500",
			field: search.FieldDescription, check: func(t *testing.T, hits []search.Hit) {
				text, matched := joinSnippet(hits[0].Snippet)
				if !slices.Equal(matched, []string{"pelican"}) {
					t.Errorf("matched = %q, want pelican", matched)
				}
				notes := strings.Join(strings.Fields(longNotes), " ")
				at := strings.Index(notes, text)
				wordAt := func(i int) bool { return unicode.IsLetter(rune(notes[i])) }
				if at <= 0 || wordAt(at-1) || wordAt(at+len(text)) || len(text) > 170 || len(text) < 120 {
					t.Errorf("snippet %q is not about 160 characters of whole words from the notes", text)
				}
			}},
	}
}

func ptr[T any](v T) *T { return &v }

func snippetIs(want ...search.Segment) func(t *testing.T, hits []search.Hit) {
	return func(t *testing.T, hits []search.Hit) {
		if !slices.Equal(hits[0].Snippet, want) {
			t.Errorf("snippet = %+v, want %+v", hits[0].Snippet, want)
		}
	}
}

// joinSnippet gives a snippet's text and its matched words.
func joinSnippet(segments []search.Segment) (string, []string) {
	var text strings.Builder
	var matched []string
	for _, s := range segments {
		text.WriteString(s.Text)
		if s.Match {
			matched = append(matched, s.Text)
		}
	}
	return text.String(), matched
}

func noExactHit(t *testing.T, hits []search.Hit) {
	for _, h := range hits {
		if h.Exact {
			t.Errorf("%s is an exact hit, want none", h.ID)
		}
	}
}
