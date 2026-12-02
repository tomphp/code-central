package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

func runSearch(ctx context.Context, e Env, args []string) error {
	fs := flagSet("search")
	project := addScope(fs)
	kind := fs.String("kind", "", "")
	finished := fs.Bool("finished", false, "")
	limit := fs.Int("limit", 0, "")
	var states, labels strs
	fs.Var(&states, "state", "")
	fs.Var(&labels, "label", "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return usagef("expected a query")
	}
	sc, err := resolveScope(e, *project)
	if err != nil {
		return err
	}
	in := api.SearchInput{Query: strings.Join(words, " "), Kind: api.RecordKind(*kind), Labels: labels, Limit: *limit}
	for _, s := range states {
		in.State = append(in.State, domain.State(s))
	}
	if isSet(fs, "finished") {
		in.Finished = finished
	}
	result, err := sc.client.Search(ctx, sc.project, in)
	if err != nil {
		return err
	}
	for _, h := range result.Hits {
		fmt.Fprintf(e.Stdout, "%s  %s  %s  (%s)\n    %s\n", h.ID, hitState(h), h.Title, h.Field, snippet(h.Snippet))
	}
	return nil
}

// hitState is a Ticket Hit's State, or whether a Spec Hit is finished.
func hitState(h api.SearchHit) string {
	switch {
	case h.State != "":
		return string(h.State)
	case h.Finished:
		return "Finished"
	}
	return "Unfinished"
}

func snippet(segments []api.SnippetSegment) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteString(s.Text)
	}
	return b.String()
}
