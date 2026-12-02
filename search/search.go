// Package search finds a Project's Specs and Tickets by Exact ID, exact
// title or ranked words (Spec code-central-1387). It knows nothing of the
// domain or the Store: callers map their records to Documents, so an
// index on disk can replace the in-memory one without touching them.
package search

// Kind says whether a Document is a Spec or a Ticket.
type Kind string

const (
	Spec   Kind = "spec"
	Ticket Kind = "ticket"
)

// The names of a Document's Fields. A Hit for an Exact ID names FieldID,
// which no Document carries.
const (
	FieldTitle         = "title"
	FieldBody          = "body"
	FieldDescription   = "description"
	FieldComment       = "comment"
	FieldRound         = "round"
	FieldFailureReport = "failure_report"
	FieldID            = "id"
)

// Document is one Spec or Ticket as the Index sees it.
type Document struct {
	Kind    Kind
	Project string
	// ID is the display ID, such as code-central-1388; Number is its
	// number, shared by Specs and Tickets within a Project.
	ID       string
	Number   int
	State    string
	Finished bool
	Labels   []string
	// SpecID and SpecTitle name a Ticket's Spec.
	SpecID    string
	SpecTitle string
	Fields    []Field
}

// Field is a named text field: a title, a body, or every comment.
type Field struct {
	Name  string
	Texts []string
}

// Query is what to search for and how many Hits to return.
type Query struct {
	Text string
	// Limit is DefaultLimit when zero or less, and at most MaxLimit.
	Limit int
}

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Filters narrow the Hits, Exact Hits included. A zero Filters keeps
// every record.
type Filters struct {
	Kind Kind
	// States keeps Tickets in one of these States, and so only Tickets.
	States []string
	// Labels keeps records with all of these Labels.
	Labels   []string
	Finished *bool
}

// Hit is one record found, with why it was found.
type Hit struct {
	Kind      Kind
	ID        string
	Number    int
	Title     string
	State     string
	Finished  bool
	SpecID    string
	SpecTitle string
	// Exact marks the record the query names by Exact ID or exact title.
	Exact bool
	// Field is the field that matched best, and Snippet the words around
	// the best match in it.
	Field   string
	Snippet []Segment
}

// Segment is a piece of a snippet, marked when it is a matched word.
type Segment struct {
	Text  string
	Match bool
}

// Index holds Documents by Project and searches them. It is safe for
// concurrent Put and Search.
type Index interface {
	// Put adds doc, replacing any Document with the same Project and ID.
	Put(doc Document)
	// Search returns the Hits for q in project, best first, one per record.
	Search(project string, q Query, f Filters) []Hit
}
