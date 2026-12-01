package foundation

import (
	"time"

	"github.com/tomoram/code-central/domain"
)

// Entered is when t moved into its current State (its last write, if no
// move records it), from its head.
func Entered(t domain.Ticket) time.Time {
	if t.Head.Entered.IsZero() {
		return t.Updated
	}
	return t.Head.Entered
}
