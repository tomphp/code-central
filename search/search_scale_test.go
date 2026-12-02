//go:build scale

// The Scale tier's checks for search: build time, p95 latency and heap over
// a generated store, and the benchmarks that give the same figures by hand
// (`go test -tags scale -bench . ./search/`; `make scale` runs only the test).

package search_test

import (
	"fmt"
	"math/rand"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/search"
)

const (
	scaleTickets = 10_000
	scaleSpecs   = 1_000

	buildBudget  = 3 * time.Second
	p95Budget    = 50 * time.Millisecond
	heapMultiple = 3
)

var commonWords = strings.Fields("the a of to and in is for with on the build test review ticket spec failure retry session token refresh queue login flaky release factory store service search index migrate scheduler authentication kangaroo")

var vocabulary = func() []string {
	words := append([]string{}, commonWords...)
	for i := len(words); i < 3000; i++ {
		words = append(words, fmt.Sprintf("%s%c%c", commonWords[i%len(commonWords)], 'a'+i/26%26, 'a'+i%26))
	}
	return words
}()

var scaleQueries = []string{
	"code-central-5000", "5000", "#7321",
	"Flaky login test 17", "Migrate the scheduler",
	"migr", "sched", "refre",
	"schedular", "authentcation", "kangarooo",
	"\"token refresh failed\"", "\"retry the build\"",
	"the", "test", "build review", "flaky login",
	"zebra4242", "rarity9001 build", "wordnine777",
}

// scaleDocs generates a reproducible corpus and the size in bytes of its text.
func scaleDocs() ([]search.Document, int) {
	rng := rand.New(rand.NewSource(1))
	zipf := rand.NewZipf(rng, 1.1, 1, uint64(len(vocabulary)-1))
	sentence := func(words int, rare string) string {
		parts := make([]string, words)
		for i := range parts {
			parts[i] = vocabulary[zipf.Uint64()]
		}
		if rare != "" {
			parts[rng.Intn(words)] = rare
		}
		return strings.Join(parts, " ")
	}
	var docs []search.Document
	size := 0
	add := func(d search.Document) {
		for _, f := range d.Fields {
			for _, text := range f.Texts {
				size += len(text)
			}
		}
		docs = append(docs, d)
	}
	for n := 1; n <= scaleTickets+scaleSpecs; n++ {
		rare := fmt.Sprintf("rarity%d", n)
		title := sentence(6, rare)
		d := search.Document{
			Project: project, ID: fmt.Sprintf("code-central-%d", n), Number: n, State: "Done", Finished: n%5 != 0,
			Fields: []search.Field{{Name: search.FieldTitle, Texts: []string{title}}},
		}
		if n%11 == 0 { // 1,000 of the 11,000 records
			d.Kind = search.Spec
			d.Fields = append(d.Fields, search.Field{Name: search.FieldBody, Texts: []string{sentence(300, "")}})
		} else {
			d.Kind = search.Ticket
			d.Fields = append(d.Fields,
				search.Field{Name: search.FieldDescription, Texts: []string{sentence(120, "")}},
				search.Field{Name: search.FieldComment, Texts: []string{sentence(40, ""), sentence(40, "")}})
		}
		add(d)
	}
	return docs, size
}

func buildIndex(docs []search.Document) *search.Memory {
	idx := search.NewMemory()
	for _, d := range docs {
		idx.Put(d)
	}
	return idx
}

func percentile(durations []time.Duration, p int) time.Duration {
	sorted := append([]time.Duration{}, durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)*p/100]
}

func liveHeap() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// TestScaleSearchOver11000RecordsBuildsQuicklyAnswersFastAndStaysSmall holds
// an Index of 10,000 Tickets and 1,000 Specs to a full build within
// buildBudget, a p95 search latency within p95Budget over a fixed query mix,
// and a live heap of at most heapMultiple times the indexed text. It is a
// scale test, built only with -tags scale and run by `make scale`: building
// and timing an Index this size is too slow and load-sensitive for the fast
// suite.
//
// Not parallel, so it is timed alone rather than beside the package's others.
func TestScaleSearchOver11000RecordsBuildsQuicklyAnswersFastAndStaysSmall(t *testing.T) {
	docs, textSize := scaleDocs()

	before := liveHeap()
	start := time.Now()
	idx := buildIndex(docs)
	built := time.Since(start)
	heap := int64(liveHeap()) - int64(before)

	if built > buildBudget {
		t.Errorf("full build took %v, want at most %v", built, buildBudget)
	}
	if limit := int64(heapMultiple * textSize); heap > limit {
		t.Errorf("live heap grew %d bytes for %d bytes of text, want at most %d (%dx)", heap, textSize, limit, heapMultiple)
	}

	var latencies []time.Duration
	for round := 0; round < 20; round++ {
		for _, q := range scaleQueries {
			began := time.Now()
			idx.Search(project, search.Query{Text: q}, search.Filters{})
			latencies = append(latencies, time.Since(began))
		}
	}
	if p95 := percentile(latencies, 95); p95 > p95Budget {
		t.Errorf("p95 search took %v, want at most %v", p95, p95Budget)
	}
	runtime.KeepAlive(idx)
	runtime.KeepAlive(docs)
}

func BenchmarkBuild(b *testing.B) {
	docs, _ := scaleDocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buildIndex(docs)
	}
}

func BenchmarkSearch(b *testing.B) {
	docs, _ := scaleDocs()
	idx := buildIndex(docs)
	for _, q := range scaleQueries {
		b.Run(q, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				idx.Search(project, search.Query{Text: q}, search.Filters{})
			}
		})
	}
}
