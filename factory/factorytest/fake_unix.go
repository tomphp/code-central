//go:build unix

// How the fakes are named on PATH and take stop signals on Unix.

package factorytest

import (
	"os"
	"syscall"
)

// exeSuffix ends the name of a program on PATH.
const exeSuffix = ""

// waitSignals are the signals a Wait step notes.
var waitSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM}

// signalName is sig as Signals lists it, whether it ends the run and
// with what exit code: SIGTERM ends it, and SIGINT ends it only when
// interruptEnds, else it is noted and ignored.
func signalName(sig os.Signal, interruptEnds bool) (name string, code int, ends bool) {
	switch {
	case sig == syscall.SIGTERM:
		return "TERM", 143, true
	case interruptEnds:
		return "INT", interruptedExit, true
	}
	return "INT", 0, false
}

// inUse says err is a file held open by another process, which only
// Windows refuses to read.
func inUse(error) bool { return false }
