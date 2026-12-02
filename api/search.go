package api

import (
	"net/url"
	"strconv"

	"github.com/tomoram/code-central/domain"
)

// SearchInput is search's input: the query and the filters every Hit
// must match, Exact Hits included.
type SearchInput struct {
	Query string     `json:"query" desc:"Words to find, or a Spec's or Ticket's ID; an empty query finds nothing." required:"true"`
	Kind  RecordKind `json:"kind,omitempty" enum:"spec,ticket" desc:"Only Specs or only Tickets."`
	// State applies to Tickets, so a State given without a kind leaves
	// Specs out.
	State    []domain.State `json:"state,omitempty" desc:"Only Tickets in one of these States."`
	Labels   []string       `json:"labels,omitempty" query:"label" desc:"Only records with all of these Labels."`
	Finished *bool          `json:"finished,omitempty" desc:"Only finished (true) or unfinished (false) records: a Ticket Done or Cancelled, a Spec whose Tickets all are."`
	// Limit caps the Hits; zero is the default, 20, and the most is 100.
	// Over HTTP it is the limit parameter, which DecodeQuery reads.
	Limit int `json:"limit,omitempty" desc:"The most Hits to return: 20 by default, at most 100."`
}

// DecodeQuery reads the limit from q's limit parameter.
func (in *SearchInput) DecodeQuery(q url.Values) error {
	s := q.Get("limit")
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return InvalidField("limit", "the limit is a whole number, not %q", s)
	}
	in.Limit = n
	return nil
}

// EncodeQuery adds the limit to q, when one is given.
func (in SearchInput) EncodeQuery(q url.Values) {
	if in.Limit != 0 {
		q.Set("limit", strconv.Itoa(in.Limit))
	}
}

// SearchResult is search's answer: the Hits, best first, Exact Hits
// before the rest.
type SearchResult struct {
	Hits []SearchHit `json:"hits"`
}

// SearchHit is one Spec or Ticket a search found.
type SearchHit struct {
	Kind  RecordKind `json:"kind"`
	ID    string     `json:"id"`
	Title string     `json:"title"`
	// State is a Ticket's; a Spec has none and says Finished instead.
	State    domain.State `json:"state,omitempty"`
	Finished bool         `json:"finished"`
	// SpecID and SpecTitle are a Ticket's Spec's.
	SpecID    string `json:"spec_id,omitempty"`
	SpecTitle string `json:"spec_title,omitempty"`
	// Exact says the query was the record's ID.
	Exact bool `json:"exact"`
	// Field is the field that matched best: title, body, description,
	// comment, round or failure_report.
	Field   string           `json:"field"`
	Snippet []SnippetSegment `json:"snippet"`
}

// SnippetSegment is a run of a Hit's snippet text, matched or not.
type SnippetSegment struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}
