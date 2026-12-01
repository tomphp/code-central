package foundation_test

import (
	"testing"
	"time"

	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
)

func TestEnteredIsTheHeadsMoveFallingBackToTheLastWrite(t *testing.T) {
	t.Parallel()
	moved, written := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	tk := domain.Ticket{Updated: written}
	if got := foundation.Entered(tk); !got.Equal(written) {
		t.Fatalf("with no move, entered %v, want the last write %v", got, written)
	}
	tk.Head.Entered = moved
	if got := foundation.Entered(tk); !got.Equal(moved) {
		t.Fatalf("entered %v, want the move %v", got, moved)
	}
}
