package ci_test

import (
	"reflect"
	"testing"

	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

func TestRespondChangesTheCommitsResponseOnACopyAddingOneWhenThereIsNone(t *testing.T) {
	t.Parallel()
	stored := []domain.CIResponse{{Repository: "acme", Commit: "aaa"}, {Repository: "web", Commit: "aaa"}}
	p := domain.Project{CIResponses: stored}
	ci.Respond(&p, "web", "aaa", func(r *domain.CIResponse) { r.FixTicket = 9 })
	ci.Respond(&p, "acme", "bbb", func(r *domain.CIResponse) { r.LandAnyway = at(7) })
	want := []domain.CIResponse{{Repository: "acme", Commit: "aaa"}, {Repository: "web", Commit: "aaa", FixTicket: 9}, {Repository: "acme", Commit: "bbb", LandAnyway: at(7)}}
	if !reflect.DeepEqual(p.CIResponses, want) {
		t.Fatalf("responses %+v, want %+v", p.CIResponses, want)
	}
	if stored[1].FixTicket != 0 {
		t.Fatalf("the stored list changed to %+v", stored)
	}
}
