package watchers_test

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/watchers"
)

func program(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("no %s", name)
	}
	return p
}

// A child reads the lines written to its stdin, and stops cleanly once
// it closes, with its exit code known.
func TestAChildReadsItsStdinAndStopsWhenItCloses(t *testing.T) {
	cmd := exec.Command(program(t, "cat")) // echoes stdin until it closes
	out := &codecentraltest.SyncBuffer{}
	cmd.Stdout = out
	child, err := watchers.StartChild(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if child.Pid() <= 0 {
		t.Fatalf("pid %d", child.Pid())
	}
	if err := child.WriteLine("drain"); err != nil {
		t.Fatal(err)
	}
	codecentraltest.Eventually(t, func() bool { return strings.Contains(out.String(), "drain\n") }, "cat never echoed the line: %q", out)
	child.Stop(clock.NewFake(time.Now()))
	if err := child.Err(); err != nil || child.ExitCode() != 0 {
		t.Fatalf("exit %d (%v), want 0", child.ExitCode(), err)
	}
}

// A child that ignores its stdin closing is killed once the stop limit
// passes on the clock.
func TestAChildThatIgnoresItsStdinClosingIsKilledAfterTheStopLimit(t *testing.T) {
	clk := clock.NewFake(time.Now())
	child, err := watchers.StartChild(exec.Command(program(t, "sleep"), "600"))
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		child.Stop(clk)
	}()
	clk.BlockUntil(1)
	clk.Advance(watchers.StopLimit)
	<-stopped
	if child.ExitCode() != -1 {
		t.Fatalf("exit %d (%v), want -1: killed", child.ExitCode(), child.Err())
	}
}
