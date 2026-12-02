// The Factory Log: the last lines of each Project's Managed Factory, in
// memory.
package managedfactory

import (
	"sync"

	"github.com/tomoram/code-central/api"
)

// LogLines is how many lines the Factory Log keeps of each Project.
const LogLines = 1000

// Log is the Factory Log: the last LogLines lines of each Project's
// Managed Factory, in memory, so they are lost when the service restarts.
// Each line is what the Factory wrote to stdout or stderr, or one of the
// service's own about running it. Build one with NewLog.
type Log struct {
	mu    sync.Mutex
	logs  map[string]*ring
	feeds map[string]map[*LogFeed]struct{}
}

// NewLog is an empty Factory Log.
func NewLog() *Log {
	return &Log{logs: map[string]*ring{}, feeds: map[string]map[*LogFeed]struct{}{}}
}

// Append adds line to project's lines, dropping its oldest once it holds
// LogLines.
func (l *Log) Append(project, line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.logs[project]
	if r == nil {
		r = &ring{lines: make([]string, LogLines)}
		l.logs[project] = r
	}
	r.add(line)
	for f := range l.feeds[project] {
		select {
		case f.wake <- struct{}{}:
		default:
		}
	}
}

// LogFeed follows one Project's Factory Log: Next gives the lines taken
// since it last did each time Wake fires, until Stop.
type LogFeed struct {
	log     *Log
	project string
	wake    chan struct{}
	after   int
}

// Follow starts a feed of project's lines after line number after (0 for
// all held), as a reconnect's Last-Event-ID asks. A number beyond the
// newest is none the Log gave, so the feed starts from the oldest held.
func (l *Log) Follow(project string, after int) *LogFeed {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.logs[project]; after < 0 || r == nil || after > r.total {
		after = 0
	}
	f := &LogFeed{log: l, project: project, wake: make(chan struct{}, 1), after: after}
	if l.feeds[project] == nil {
		l.feeds[project] = map[*LogFeed]struct{}{}
	}
	l.feeds[project][f] = struct{}{}
	f.wake <- struct{}{}
	return f
}

// Wake fires when Next may have lines to give.
func (f *LogFeed) Wake() <-chan struct{} { return f.wake }

// Next gives the held lines after the last it gave, oldest first.
func (f *LogFeed) Next() []api.FactoryLogLine {
	f.log.mu.Lock()
	defer f.log.mu.Unlock()
	r := f.log.logs[f.project]
	if r == nil {
		return nil
	}
	var out []api.FactoryLogLine
	for i, line := range r.all() {
		if seq := r.total - r.n + i + 1; seq > f.after {
			out = append(out, api.FactoryLogLine{Seq: seq, Line: line})
		}
	}
	if len(out) > 0 {
		f.after = out[len(out)-1].Seq
	}
	return out
}

// Stop ends the feed.
func (f *LogFeed) Stop() {
	f.log.mu.Lock()
	defer f.log.mu.Unlock()
	delete(f.log.feeds[f.project], f)
	if len(f.log.feeds[f.project]) == 0 {
		delete(f.log.feeds, f.project)
	}
}

// Lines is project's lines, oldest first.
func (l *Log) Lines(project string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.logs[project]; r != nil {
		return r.all()
	}
	return nil
}

// ring holds the last len(lines) lines added: next is where the next one
// goes, n how many are held, and total how many it has taken.
type ring struct {
	lines []string
	next  int
	n     int
	total int
}

// add keeps line, dropping the oldest once the ring is full.
func (r *ring) add(line string) {
	r.lines[r.next] = line
	r.next = (r.next + 1) % len(r.lines)
	r.n = min(r.n+1, len(r.lines))
	r.total++
}

// all is the lines held, oldest first.
func (r *ring) all() []string {
	out := make([]string, 0, r.n)
	for i := range r.n {
		out = append(out, r.lines[(r.next-r.n+i+len(r.lines))%len(r.lines)])
	}
	return out
}
