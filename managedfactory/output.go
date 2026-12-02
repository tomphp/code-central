// What a Managed Factory writes: its lines go to the logs, and its stderr
// says why it exited.
package managedfactory

import (
	"strings"
	"sync"

	"github.com/tomoram/code-central/watchers"
)

// The Factory's stderr lines that say why it exited for the human.
var reasonMarkers = []string{"code-central-factory: refusing to start: ", "code-central-factory: stopped: "}

// output reads a Managed Factory's stdout and stderr line by line into
// the Factory Log and the service's log, keeping the last line of stderr
// and the reason it gave for exiting for the human.
type output struct {
	stdout, stderr watchers.Lines
	mu             sync.Mutex
	last, reason   string
}

// output is where project's Managed Factory's stdout and stderr go.
func (cfg Supervision) output(project string) *output {
	o := &output{}
	o.stdout.Line = func(line string) { cfg.wrote(project, line) }
	o.stderr.Line = func(line string) {
		o.note(line)
		cfg.wrote(project, line)
	}
	return o
}

// note keeps a stderr line as the last, and as the reason when it carries
// one of the markers.
func (o *output) note(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.last = line
	for _, marker := range reasonMarkers {
		if _, reason, ok := strings.Cut(line, marker); ok {
			o.reason = reason
		}
	}
}

// flush gives the Log any unfinished last lines, once the Factory has
// exited.
func (o *output) flush() {
	o.stdout.Flush()
	o.stderr.Flush()
}

// lastLine is the last line written to stderr.
func (o *output) lastLine() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.last
}

// failure is the reason the Factory gave for exiting for the human, else
// its last line.
func (o *output) failure() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case o.reason != "":
		return o.reason
	case o.last != "":
		return o.last
	}
	return "the Factory exited for the human without saying why"
}
