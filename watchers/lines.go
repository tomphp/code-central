// Reading a child's output a line at a time, for its log and its last
// line before a crash.
package watchers

import (
	"io"
	"strings"
	"sync"
)

// Lines is an io.Writer that gives Line each line written to it, without
// its newline, as the line completes; Flush gives it an unfinished last
// line. It is safe for concurrent use; Line is called under its lock.
type Lines struct {
	Line    func(line string)
	mu      sync.Mutex
	partial string
}

// Write gives Line each line p completes.
func (l *Lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	rest := l.partial + string(p)
	for {
		line, after, found := strings.Cut(rest, "\n")
		if !found {
			break
		}
		l.Line(strings.TrimSuffix(line, "\r"))
		rest = after
	}
	l.partial = rest
	return len(p), nil
}

// Flush gives Line the unfinished last line, if there is one.
func (l *Lines) Flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.partial != "" {
		l.Line(l.partial)
		l.partial = ""
	}
}

// lastLine passes what a Watcher writes to stderr on to w, keeping
// the last line with text on it.
type lastLine struct {
	w     io.Writer
	lines Lines
	mu    sync.Mutex
	last  string
}

func newLastLine(w io.Writer) *lastLine {
	l := &lastLine{w: w}
	l.lines.Line = l.keep
	return l
}

func (l *lastLine) keep(line string) {
	if line = strings.TrimSpace(line); line != "" {
		l.mu.Lock()
		l.last = line
		l.mu.Unlock()
	}
}

// Write keeps p's last line and passes p on.
func (l *lastLine) Write(p []byte) (int, error) {
	l.lines.Write(p)
	if l.w == nil {
		return len(p), nil
	}
	return l.w.Write(p)
}

// String is the last line written, a partial one included.
func (l *lastLine) String() string {
	l.lines.Flush()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last
}
