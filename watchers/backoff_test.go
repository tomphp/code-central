package watchers_test

import (
	"testing"
	"time"

	"github.com/tomoram/code-central/watchers"
)

// Each crash in a streak doubles the wait before the restart, from a
// second to five minutes, where the streak is at its ceiling.
func TestABackoffDoublesEachCrashToTheCeiling(t *testing.T) {
	var b watchers.Backoff
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second,
		32 * time.Second, 64 * time.Second, 128 * time.Second, 256 * time.Second, 5 * time.Minute, 5 * time.Minute}
	for i, w := range want {
		wait, restarts := b.Crashed(time.Millisecond)
		if wait != w || restarts != i+1 {
			t.Fatalf("crash %d: wait %v, restart %d; want %v, %d", i+1, wait, restarts, w, i+1)
		}
		if b.AtCeiling() != (w == watchers.MaxBackoff) {
			t.Fatalf("crash %d: at the ceiling %v after a wait of %v", i+1, b.AtCeiling(), w)
		}
	}
}

// A run that lasts ResetAfter ends the streak: the next crash waits a
// second again and counts as the first restart.
func TestARunOfResetAfterEndsTheStreak(t *testing.T) {
	var b watchers.Backoff
	for range 3 {
		b.Crashed(time.Millisecond)
	}
	if wait, restarts := b.Crashed(watchers.ResetAfter); wait != watchers.FirstBackoff || restarts != 1 {
		t.Fatalf("after a steady run: wait %v, restart %d; want %v, 1", wait, restarts, watchers.FirstBackoff)
	}
	if wait, restarts := b.Crashed(watchers.ResetAfter - time.Second); wait != 2*watchers.FirstBackoff || restarts != 2 {
		t.Fatalf("after a shorter run: wait %v, restart %d; want %v, 2", wait, restarts, 2*watchers.FirstBackoff)
	}
}
