package search

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// The ranking's tuning, held by the golden-query table rather than fixed
// by the Spec.
const (
	k1 = 1.2
	b  = 0.75
	// prefixWeight and typoWeight scale a word matched only as a prefix
	// or one edit away, below an exact match of it.
	prefixWeight = 0.9
	typoWeight   = 0.5
	// openBoost lifts open work a little over finished.
	openBoost = 1.1
	// typoLength is the fewest letters a word needs to match a typo.
	typoLength = 5
)

var fieldWeights = map[string]float64{
	FieldTitle: 4, FieldBody: 2, FieldDescription: 2,
	FieldComment: 1, FieldRound: 1, FieldFailureReport: 1,
}

// searcher gathers one Search's Hits: Exact Hits first, then the ranked.
type searcher struct {
	query   ParsedQuery
	filters Filters
	limit   int
	corpus  *corpus
	hits    []Hit
	seen    map[*record]bool
}

// keeps says whether r passes the filters and is not yet a Hit.
func (s *searcher) keeps(r *record) bool {
	f, doc := s.filters, r.doc
	switch {
	case s.seen[r]:
		return false
	case f.Kind != "" && doc.Kind != f.Kind:
		return false
	case len(f.States) > 0 && (doc.Kind != Ticket || !slices.Contains(f.States, doc.State)):
		return false
	case f.Finished != nil && doc.Finished != *f.Finished:
		return false
	}
	for _, label := range f.Labels {
		if !slices.Contains(doc.Labels, label) {
			return false
		}
	}
	return true
}

func (s *searcher) add(r *record, h Hit) {
	if s.seen == nil {
		s.seen = map[*record]bool{}
	}
	s.seen[r] = true
	s.hits = append(s.hits, h)
}

func (s *searcher) full() bool { return len(s.hits) >= s.limit }

func (s *searcher) addExactID(r *record) {
	if r != nil && s.keeps(r) && !s.full() {
		s.add(r, r.hit(true, FieldID, []Segment{{Text: r.title}}))
	}
}

// addExactTitles adds the records titled text, open work first, then the
// higher number.
func (s *searcher) addExactTitles(text string) {
	if s.corpus == nil {
		return
	}
	titled := slices.Clone(s.corpus.byTitle[foldTitle(text)])
	slices.SortFunc(titled, byOpenThenNumber)
	for _, r := range titled {
		if s.keeps(r) && !s.full() {
			s.add(r, r.hit(true, FieldTitle, r.titleSnippet(r.titleStems())))
		}
	}
}

func byOpenThenNumber(x, y *record) int {
	if x.doc.Finished != y.doc.Finished {
		if x.doc.Finished {
			return 1
		}
		return -1
	}
	return cmp.Compare(y.doc.Number, x.doc.Number)
}

// scored is a record's BM25 score, with the stem that matched each query
// word best in it.
type scored struct {
	record *record
	score  float64
	best   []bestMatch
}

type bestMatch struct {
	stem  string
	score float64
}

// addRanked adds the records the words match, best first.
func (s *searcher) addRanked() {
	if s.corpus == nil || s.full() {
		return
	}
	words := s.words()
	results := map[*record]*scored{}
	for i, expansions := range words {
		for stem, weight := range expansions {
			for r := range s.corpus.postings[stem] {
				if !s.keeps(r) {
					continue
				}
				res := results[r]
				if res == nil {
					res = &scored{record: r, best: make([]bestMatch, len(words))}
					results[r] = res
				}
				if score := weight * s.corpus.bm25(r, stem); score > res.best[i].score {
					res.best[i] = bestMatch{stem, score}
				}
			}
		}
	}
	ranked := make([]*scored, 0, len(results))
	for r, res := range results {
		if r.hasPhrases(s.query.Phrases) {
			res.total()
			ranked = append(ranked, res)
		}
	}
	slices.SortFunc(ranked, func(x, y *scored) int {
		if c := cmp.Compare(y.score, x.score); c != 0 {
			return c
		}
		return byOpenThenNumber(x.record, y.record)
	})
	for _, res := range ranked[:min(len(ranked), s.limit-len(s.hits))] {
		s.add(res.record, s.hit(res, words))
	}
}

// total sums the words' scores, scaled down by the share of query words
// that matched, and lifts open work.
func (res *scored) total() {
	matched := 0
	for _, m := range res.best {
		if m.score > 0 {
			res.score += m.score
			matched++
		}
	}
	coverage := float64(matched) / float64(len(res.best))
	res.score *= coverage * coverage
	if !res.record.doc.Finished {
		res.score *= openBoost
	}
}

// hit names the field that gave res the most score, and marks every word
// of the record a query word matched.
func (s *searcher) hit(res *scored, words []map[string]float64) Hit {
	r, fields := res.record, map[string]float64{}
	for _, m := range res.best {
		parts, sum := s.corpus.fieldParts(r, m.stem)
		for name, part := range parts {
			fields[name] += m.score * part / sum
		}
	}
	marked := map[string]bool{}
	for _, expansions := range words {
		for stem := range expansions {
			if r.uses(stem) {
				marked[stem] = true
			}
		}
	}
	field := bestField(fields)
	return r.hit(false, field, r.snippet(field, marked))
}

// words gives each query word, phrase words included, the stems it
// matches with each one's weight.
func (s *searcher) words() []map[string]float64 {
	var words []map[string]float64
	for _, w := range s.query.Words {
		words = append(words, s.corpus.expand(w))
	}
	for _, phrase := range s.query.Phrases {
		for _, w := range phrase {
			words = append(words, map[string]float64{Stem(w): 1})
		}
	}
	return words
}

// expand finds the stems a query word matches: its own, those of words
// it begins when it is a prefix, and those of words one edit away when it
// is long enough.
func (c *corpus) expand(w QueryWord) map[string]float64 {
	stems := map[string]float64{Stem(w.Word): 1}
	fuzzy := runeCount(w.Word) >= typoLength
	if !w.Prefix && !fuzzy {
		return stems
	}
	for word, stem := range c.vocabulary {
		switch {
		case w.Prefix && strings.HasPrefix(word, w.Word):
			stems[stem] = max(stems[stem], prefixWeight)
		case fuzzy && oneEditApart(w.Word, word):
			stems[stem] = max(stems[stem], typoWeight)
		}
	}
	return stems
}

// bm25 scores stem in r by BM25F: each field's frequency of it weighted
// and normalised by the field's length before saturating.
func (c *corpus) bm25(r *record, stem string) float64 {
	tf := 0.0
	for name, counts := range r.counts {
		if n := counts[stem]; n > 0 {
			tf += c.fieldPart(r, name, n)
		}
	}
	n, df := float64(len(c.records)), float64(len(c.postings[stem]))
	idf := math.Log(1 + (n-df+0.5)/(df+0.5))
	return idf * tf * (k1 + 1) / (tf + k1)
}

// fieldParts splits stem's weighted frequency in r by field, with its sum.
func (c *corpus) fieldParts(r *record, stem string) (map[string]float64, float64) {
	parts, sum := map[string]float64{}, 0.0
	for name, counts := range r.counts {
		if n := counts[stem]; n > 0 {
			parts[name] = c.fieldPart(r, name, n)
			sum += parts[name]
		}
	}
	return parts, sum
}

func (c *corpus) fieldPart(r *record, name string, count int) float64 {
	average := float64(c.fieldWords[name]) / float64(c.fieldCounts[name])
	return weightOf(name) * float64(count) / (1 - b + b*float64(r.lengths[name])/average)
}

func weightOf(field string) float64 {
	if w, ok := fieldWeights[field]; ok {
		return w
	}
	return 1
}

// bestField is the field that gave the most score, the earliest name on
// a tie so the choice is stable.
func bestField(fields map[string]float64) string {
	best := ""
	for name, v := range fields {
		if best == "" || v > fields[best] || (v == fields[best] && name < best) {
			best = name
		}
	}
	return best
}

func (r *record) hit(exact bool, field string, snippet []Segment) Hit {
	d := r.doc
	return Hit{
		Kind: d.Kind, ID: d.ID, Number: d.Number, Title: r.title, State: d.State, Finished: d.Finished,
		SpecID: d.SpecID, SpecTitle: d.SpecTitle, Exact: exact, Field: field, Snippet: snippet,
	}
}
