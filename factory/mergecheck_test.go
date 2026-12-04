package factory_test

import (
	"testing"

	"github.com/tomoram/code-central/domain"

	"github.com/tomoram/code-central/factory/factorytest"
)

// bothFiles is a Check Command that fails once the merge holds a.txt and
// b.txt, as two Tickets that each pass alone do together.
const bothFiles = "test ! -e a.txt || test ! -e b.txt"

// aMergeThatBreaksTheCheck is an Accepted Ticket whose branch adds b.txt,
// onto a base that has since gained a.txt: a clean merge, with a tree the
// Check Command refuses.
func aMergeThatBreaksTheCheck(h *factorytest.Rig, checkOn bool) (id string) {
	h.SetCheckCommand(bothFiles)
	h.SetMergeCheck(checkOn)
	id, _ = accepted(h, "Add b", "b.txt", "b\n")
	h.CommitOn("main", "a.txt", "a\n")
	return id
}

func TestAMergeWhoseCheckCommandFailsLeavesTheBaseAndSendsTheTicketBack(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.RealGit())
	id := aMergeThatBreaksTheCheck(h, true)
	base := h.Tip("main")

	h.Script(id, factorytest.Wait())
	h.Start()
	if !movedTo(h.Ticket(id), domain.Accepted, domain.Ready) {
		t.Fatalf("%s wasn't sent back: %+v", id, h.Ticket(id).Moves)
	}

	if h.Tip("main") != base {
		t.Error("main moved though the Check Command failed on the merge")
	}
	if !commented(h.Ticket(id), bothFiles, "fails on the merge") {
		t.Errorf("no send_back note naming the Check Command: %+v", h.Ticket(id).Comments)
	}
}

func TestAMergeWhoseCheckCommandPassesLands(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.RealGit())
	h.SetCheckCommand("test -e b.txt")
	h.SetMergeCheck(true)
	id, _ := accepted(h, "Add b", "b.txt", "b\n")
	h.CommitOn("main", "a.txt", "a\n")

	h.Start()
	h.WantState(id, domain.Done)
}

func TestWithTheMergeCheckOffAMergeLandsWhateverTheCheckCommandSays(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.RealGit())
	id := aMergeThatBreaksTheCheck(h, false)

	h.Start()
	h.WantState(id, domain.Done)
}

func TestAMergeOntoABaseThatHasNotMovedIsNotChecked(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.RealGit())
	h.SetCheckCommand("false")
	h.SetMergeCheck(true)
	id, _ := accepted(h, "Add b", "b.txt", "b\n")

	h.Start()
	h.WantState(id, domain.Done)
}
