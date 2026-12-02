// The Factory Log: the last lines of each Project's Managed Factory, in
// memory.
package managedfactory

import "sync"

// LogLines is how many lines the Factory Log keeps of each Project.
const LogLines = 1000

// Log is the Factory Log: the last LogLines lines of each Project's
// Managed Factory, in memory, so they are lost when the service restarts.
// Each line is what the Factory wrote to stdout or stderr, or one of the
// service's own about running it. Build one with NewLog.
type Log struct {
	mu   sync.Mutex
	logs map[string]*ring
}

// NewLog is an empty Factory Log.
func NewLog() *Log { return &Log{logs: map[string]*ring{}} }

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
// goes, and n how many are held.
type ring struct {
	lines []string
	next  int
	n     int
}

// add keeps line, dropping the oldest once the ring is full.
func (r *ring) add(line string) {
	r.lines[r.next] = line
	r.next = (r.next + 1) % len(r.lines)
	r.n = min(r.n+1, len(r.lines))
}

// all is the lines held, oldest first.
func (r *ring) all() []string {
	out := make([]string, 0, r.n)
	for i := range r.n {
		out = append(out, r.lines[(r.next-r.n+i+len(r.lines))%len(r.lines)])
	}
	return out
}
