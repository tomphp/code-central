// A child process of the service, as the Watchers and the Managed
// Factories are run: started with a pipe to its stdin, stopped by closing
// it, and killed if it hasn't exited in the stop limit.
package watchers

import (
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/tomoram/code-central/clock"
)

// StopLimit bounds how long a child has to exit once its stdin closes
// before it is killed.
const StopLimit = 10 * time.Second

// Child is one child process of the service, a Watcher or a Managed
// Factory, with a pipe to its stdin, which it exits on closing.
type Child struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	closeStdin sync.Once
	done       chan struct{}
	err        error
}

// StartChild starts cmd with a pipe to its stdin; cmd's Stdout and Stderr
// are the caller's.
func StartChild(cmd *exec.Cmd) (*Child, error) {
	// Real time, not the supervision's clock: os/exec owns it, and it
	// bounds copying the pipes once the process has gone, which no test
	// moves a clock for.
	cmd.WaitDelay = StopLimit
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Child{cmd: cmd, stdin: stdin, done: make(chan struct{})}
	go func() {
		c.err = cmd.Wait()
		close(c.done)
	}()
	return c, nil
}

// Pid is the child's process ID.
func (c *Child) Pid() int { return c.cmd.Process.Pid }

// Done closes once the child has exited.
func (c *Child) Done() <-chan struct{} { return c.done }

// Err is why the child exited, once Done is closed: nil for exit 0, else
// the *exec.ExitError, such as "exit status 2" or "signal: killed".
func (c *Child) Err() error { return c.err }

// ExitCode is the child's exit code, once Done is closed: -1 for one
// killed by a signal.
func (c *Child) ExitCode() int { return c.cmd.ProcessState.ExitCode() }

// WriteLine writes line and a newline to the child's stdin.
func (c *Child) WriteLine(line string) error {
	_, err := io.WriteString(c.stdin, line+"\n")
	return err
}

// CloseStdin closes the child's stdin.
func (c *Child) CloseStdin() { c.closeStdin.Do(func() { c.stdin.Close() }) }

// Stop closes the child's stdin and waits for it to exit; one that
// hasn't in StopLimit on clk is killed. It returns once the child has
// exited.
func (c *Child) Stop(clk clock.Clock) {
	c.CloseStdin()
	// On clk, like every wait of the supervision's: a test moves its fake
	// clock past the stop limit to have one killed.
	select {
	case <-c.done:
	case <-clk.After(StopLimit):
		c.cmd.Process.Kill()
		<-c.done
	}
}
