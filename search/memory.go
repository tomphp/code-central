// The in-memory Index: putting records into each Project's corpus and
// searching it.

package search

import (
	"strconv"
	"strings"
	"sync"
)

// Memory is the in-memory Index: per Project, each record's words and
// their positions, with postings from each stem to the records using it.
type Memory struct {
	mu       sync.RWMutex
	projects map[string]*corpus
	// byID finds a record by its case-folded display ID, in any Project.
	byID map[string]*record
}

// NewMemory returns an empty in-memory Index.
func NewMemory() *Memory {
	return &Memory{projects: map[string]*corpus{}, byID: map[string]*record{}}
}

// corpus is one Project's records.
type corpus struct {
	records  map[string]*record
	byNumber map[int]*record
	byTitle  map[string][]*record
	postings map[string]map[*record]struct{}
	// vocabulary maps each word seen to its stem, for prefix and typo
	// matching.
	vocabulary map[string]string
	// fieldWords and fieldCounts total each field's length in words and
	// the records having it, for BM25's average field length.
	fieldWords  map[string]int
	fieldCounts map[string]int
}

// record is a Document as indexed.
type record struct {
	doc    Document
	title  string
	fields []indexedField
	// counts maps each field name to its stems' frequencies, and lengths
	// to its length in words.
	counts  map[string]map[string]int
	lengths map[string]int
}

// indexedField is one text of a field with its words.
type indexedField struct {
	name   string
	text   string
	tokens []Token
	stems  []string
}

// Put adds doc, replacing any Document with the same Project and ID.
func (m *Memory) Put(doc Document) {
	r := newRecord(doc)
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.projects[doc.Project]
	if c == nil {
		c = newCorpus()
		m.projects[doc.Project] = c
	}
	if old := c.records[doc.ID]; old != nil {
		c.remove(old)
	}
	c.add(r)
	m.byID[strings.ToLower(doc.ID)] = r
}

func newCorpus() *corpus {
	return &corpus{
		records: map[string]*record{}, byNumber: map[int]*record{}, byTitle: map[string][]*record{},
		postings: map[string]map[*record]struct{}{}, vocabulary: map[string]string{},
		fieldWords: map[string]int{}, fieldCounts: map[string]int{},
	}
}

func newRecord(doc Document) *record {
	r := &record{doc: doc, counts: map[string]map[string]int{}, lengths: map[string]int{}}
	for _, f := range doc.Fields {
		if f.Name == FieldTitle && len(f.Texts) > 0 && r.title == "" {
			r.title = f.Texts[0]
		}
		for _, text := range f.Texts {
			tokens := Tokenize(text)
			stems := make([]string, len(tokens))
			counts := r.counts[f.Name]
			if counts == nil {
				counts = map[string]int{}
				r.counts[f.Name] = counts
			}
			for i, t := range tokens {
				stems[i] = Stem(t.Word)
				counts[stems[i]]++
			}
			r.lengths[f.Name] += len(tokens)
			r.fields = append(r.fields, indexedField{name: f.Name, text: text, tokens: tokens, stems: stems})
		}
	}
	return r
}

func (c *corpus) add(r *record) {
	c.records[r.doc.ID] = r
	c.byNumber[r.doc.Number] = r
	title := foldTitle(r.title)
	c.byTitle[title] = append(c.byTitle[title], r)
	for name, counts := range r.counts {
		c.fieldWords[name] += r.lengths[name]
		c.fieldCounts[name]++
		for stem := range counts {
			if c.postings[stem] == nil {
				c.postings[stem] = map[*record]struct{}{}
			}
			c.postings[stem][r] = struct{}{}
		}
	}
	for _, f := range r.fields {
		for i, t := range f.tokens {
			c.vocabulary[t.Word] = f.stems[i]
		}
	}
}

// remove takes r's postings and totals out; its words stay in the
// vocabulary, where a word no record uses any more matches nothing.
func (c *corpus) remove(r *record) {
	title := foldTitle(r.title)
	c.byTitle[title] = deleteRecord(c.byTitle[title], r)
	for name, counts := range r.counts {
		c.fieldWords[name] -= r.lengths[name]
		c.fieldCounts[name]--
		for stem := range counts {
			delete(c.postings[stem], r)
			if len(c.postings[stem]) == 0 {
				delete(c.postings, stem)
			}
		}
	}
}

func deleteRecord(records []*record, r *record) []*record {
	kept := records[:0]
	for _, other := range records {
		if other != r {
			kept = append(kept, other)
		}
	}
	return kept
}

func foldTitle(title string) string { return strings.ToLower(strings.TrimSpace(title)) }

// Search returns the Hits for q in project, best first, one per record.
func (m *Memory) Search(project string, q Query, f Filters) []Hit {
	parsed := ParseQuery(q.Text)
	if parsed.IsEmpty() {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := searcher{query: parsed, filters: f, limit: limit(q.Limit), corpus: m.projects[project]}
	s.addExactID(m.exactID(project, parsed.ID))
	s.addExactTitles(strings.TrimSpace(q.Text))
	s.addRanked()
	return s.hits
}

// exactID finds the record an Exact ID names: by number in project, or
// by full ID in any Project.
func (m *Memory) exactID(project string, id *IDForm) *record {
	switch {
	case id == nil:
		return nil
	case id.Prefix != "":
		return m.byID[id.Prefix+"-"+strconv.Itoa(id.Number)]
	case m.projects[project] != nil:
		return m.projects[project].byNumber[id.Number]
	}
	return nil
}

func limit(n int) int {
	switch {
	case n <= 0:
		return DefaultLimit
	case n > MaxLimit:
		return MaxLimit
	}
	return n
}
