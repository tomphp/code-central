package searchindex

// The mapper: a Spec or a Ticket as the Search Index sees it. Only text
// people wrote is searched; Edits, Moves, Labels and Tags are not, and
// Labels are kept as a filter.

import (
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/search"
	"github.com/tomoram/code-central/store"
)

// textParts are the History parts a Ticket's Document is made from.
var textParts = []store.Part{store.Comments, store.Rounds, store.FailureReports}

// specDocument is Spec s of Project key, finished when it has Tickets and
// every one of them is.
func specDocument(key string, s domain.Spec, tickets []domain.Ticket) search.Document {
	return search.Document{
		Kind: search.Spec, Project: key, ID: domain.DisplayID(key, s.Number), Number: s.Number,
		Finished: specFinished(tickets), Labels: s.Labels,
		Fields: fields(
			search.Field{Name: search.FieldTitle, Texts: []string{s.Title}},
			search.Field{Name: search.FieldBody, Texts: []string{s.Body}},
		),
	}
}

// ticketDocument is Ticket t of Project key, read with textParts, in
// Spec s.
func ticketDocument(key string, t domain.Ticket, s domain.Spec) search.Document {
	return search.Document{
		Kind: search.Ticket, Project: key, ID: domain.DisplayID(key, t.Number), Number: t.Number,
		State: string(t.State), Finished: ticketFinished(t.State), Labels: t.Labels,
		SpecID: domain.DisplayID(key, s.Number), SpecTitle: s.Title,
		Fields: fields(
			search.Field{Name: search.FieldTitle, Texts: []string{t.Title}},
			search.Field{Name: search.FieldDescription, Texts: []string{t.Description}},
			search.Field{Name: search.FieldComment, Texts: commentTexts(t.Comments)},
			search.Field{Name: search.FieldRound, Texts: roundTexts(t.Rounds)},
			search.Field{Name: search.FieldFailureReport, Texts: failureReportTexts(t.FailureReports)},
		),
	}
}

// commentTexts are the Comments' bodies, finish summaries and give-up
// notes among them.
func commentTexts(cs []domain.Comment) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Body)
	}
	return out
}

// roundTexts are every Question's title, body, recommended answer and the
// human's answer.
func roundTexts(rs []domain.Round) []string {
	var out []string
	for _, r := range rs {
		for _, q := range r.Questions {
			out = append(out, q.Title, q.Body, q.Recommended, q.Answer)
		}
	}
	return out
}

func failureReportTexts(fs []domain.FailureReport) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.WhatBroke, f.Why, f.WhatToFix, f.WhereWorkStands)
	}
	return out
}

// fields are fs without their empty texts, and without a field left with
// none.
func fields(fs ...search.Field) []search.Field {
	var out []search.Field
	for _, f := range fs {
		var texts []string
		for _, s := range f.Texts {
			if s != "" {
				texts = append(texts, s)
			}
		}
		if len(texts) > 0 {
			out = append(out, search.Field{Name: f.Name, Texts: texts})
		}
	}
	return out
}

func ticketFinished(s domain.State) bool { return s == domain.Done || s == domain.Cancelled }

func specFinished(tickets []domain.Ticket) bool {
	for _, t := range tickets {
		if !ticketFinished(t.State) {
			return false
		}
	}
	return len(tickets) > 0
}
