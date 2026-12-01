package ci

import (
	"testing"

	"github.com/tomoram/code-central/domain"
)

func TestRecordNameInvertsRecordRepository(t *testing.T) {
	for _, name := range []string{"acme", "api"} {
		if got := RecordRepository("acme", RecordName("acme", name)); got != name {
			t.Errorf("RecordRepository(RecordName(%q)) = %q", name, got)
		}
	}
}

func TestPushedCommitsReadAnEmptyRepositoryAsHome(t *testing.T) {
	tk := domain.Ticket{PushedCommits: []domain.PushedCommit{{Commit: "a"}, {Repository: "api", Commit: "b"}, {Commit: "c"}}}
	if pc, ok := LatestPushedTo("acme", tk, "acme"); !ok || pc.Commit != "c" {
		t.Errorf("latest in acme = %+v, %v; want c", pc, ok)
	}
	if pc, ok := LatestPushedTo("acme", tk, "api"); !ok || pc.Commit != "b" || LatestPushed(tk).Commit != "c" {
		t.Errorf("latest in api = %+v, %v, in any = %+v; want b, then c", pc, ok, LatestPushed(tk))
	}
	if got := PushedRepositories("acme", tk); len(got) != 2 || got[0] != "acme" || got[1] != "api" {
		t.Errorf("pushed repositories = %v", got)
	}
	if got := PushedIn("acme", tk, "acme"); len(got) != 2 {
		t.Errorf("pushed in acme = %v, want two", got)
	}
}
