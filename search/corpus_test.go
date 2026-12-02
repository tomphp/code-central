// The golden table's corpus and the helpers that build its records.

package search_test

import (
	"fmt"

	"github.com/tomoram/code-central/search"
)

const project = "code-central"

// corpus is the golden table's fixed set of records.
func corpus() []search.Document {
	return append([]search.Document{
		ticket(1388, "Done", "Search palette opens from the header", spec1387,
			field(search.FieldDescription, "Open the palette with a keyboard shortcut.")),
		specDoc(1387, "Search Tickets and Specs", false,
			field(search.FieldBody, "Exact IDs and fuzzy text over every record.")),
		ticket(1400, "Ready", "Follow up on 1388 review", spec1387),
		ticket(1420, "Ready", "Unblock the firewall", spec1387,
			field(search.FieldDescription, "Port 138 is blocked by the firewall.")),
		ticket(1421, "Ready", "Reserve the 9999 port", spec1387),
		ticket(1410, "Ready", "Flaky login test", spec1387),
		ticket(1411, "In Progress", "Flaky login test", spec1387),
		ticket(1412, "Done", " flaky LOGIN test", spec1387),
		ticket(1413, "Ready", "Flaky login test retries", spec1387,
			field(search.FieldDescription, "The flaky login test is flaky: retry the flaky login test.")),
		ticket(1430, "Ready", "Authentication tokens expire early", spec1387),
		ticket(1431, "Ready", "Migrate the scheduler", spec1387),
		ticket(1432, "Ready", "Migrate the schedular", spec1387),
		ticket(1433, "Ready", "Triage the open bugs", spec1387),
		ticket(1440, "Ready", "Webhook delivery", spec1387,
			field(search.FieldDescription, "The pump overheated twice overnight.")),
		ticket(1441, "Ready", "Webhook retries", spec1387,
			field(search.FieldDescription, "It overheats when the queue is full.")),
		ticket(1450, "Ready", "Refresh the session", spec1387,
			field(search.FieldComment, "Login broke: token refresh failed after an hour.")),
		ticket(1451, "Ready", "Session expiry", spec1387,
			field(search.FieldDescription, "The failed token refresh was retried.")),
		ticket(1452, "Ready", "Token refresh", spec1387,
			field(search.FieldDescription, "It failed.")),
		ticket(1460, "Ready", "Calendar sync", spec1387,
			field(search.FieldComment, "Looks fine.", "The kangaroo exporter drops events.")),
		ticket(1461, "Ready", "Calendar import", spec1387,
			field(search.FieldRound, "Should we keep the adapter?", "Yes, keep the quokka adapter.")),
		ticket(1462, "Ready", "Calendar export", spec1387,
			field(search.FieldFailureReport, "The build hit a segfault in the linker.")),
		ticket(1470, "Ready", "Wombat migration", spec1387),
		specDoc(1471, "Burrows", false, field(search.FieldBody, "Move the wombat data.")),
		ticket(1472, "Ready", "Tunnels", spec1387, field(search.FieldComment, "Ask about the wombat.")),
		ticket(1473, "Ready", "Fencing", spec1387, field(search.FieldDescription, "Keep the bilby out.")),
		ticket(1474, "Ready", "Gates", spec1387, field(search.FieldRound, "Which animal?", "The bilby.")),
		ticket(1475, "Ready", "Locks", spec1387, field(search.FieldFailureReport, "The bilby test broke.")),
		ticket(1476, "Ready", "Boot errors", spec1387, field(search.FieldDescription, "Error 10001 on boot.")),
		ticket(1480, "Ready", "Platypus feeding schedule", spec1387,
			field(search.FieldDescription, "Feed the platypus at noon.")),
		ticket(1481, "Done", "Platypus feeding", spec1387,
			field(search.FieldDescription, "Feed the platypus at noon.")),
		ticket(1483, "Done", "Numbat survey", spec1387),
		ticket(1484, "Ready", "Survey", spec1387, field(search.FieldComment, "A numbat was seen.")),
		labelled(ticket(1490, "Ready", "Lemur cage", spec1387), "ui", "bug"),
		labelled(ticket(1491, "Ready", "Lemur feed", spec1387), "ui"),
		ticket(1495, "Ready", "Echidna spines", spec1387,
			field(search.FieldDescription, "Count the echidna spines."),
			field(search.FieldComment, "One echidna.", "Two echidna.")),
		ticket(1500, "Ready", "Long notes", spec1387, field(search.FieldDescription, longNotes)),
		{Kind: search.Ticket, Project: "other", ID: "other-42", Number: 42, State: "Ready", Fields: []search.Field{
			field(search.FieldTitle, "Rotate the signing keys"),
		}},
	}, fillers()...)
}

// longNotes holds its one matched word far from either end, so its
// snippet is cut on both sides.
const longNotes = "We spent the morning walking the shoreline and counting the birds that nest along it. " +
	"The terns were loud, the gulls louder, and the herons kept to the reeds as usual.\n\n" +
	"Late in the day a pelican landed on the old jetty and stayed until the tide turned, " +
	"which nobody had seen in years. We noted the time, the weather and the wind, " +
	"then packed up the scopes and walked back along the dunes before dark."

// fillers are 120 records sharing one word, for the limit.
func fillers() []search.Document {
	var docs []search.Document
	for n := 2000; n < 2120; n++ {
		docs = append(docs, ticket(n, "Ready", fmt.Sprintf("Filler batch %d", n), spec1387))
	}
	return docs
}

func labelled(doc search.Document, labels ...string) search.Document {
	doc.Labels = labels
	return doc
}

var spec1387 = [2]string{"code-central-1387", "Search Tickets and Specs"}

func ticket(number int, state, title string, spec [2]string, fields ...search.Field) search.Document {
	return search.Document{
		Kind: search.Ticket, Project: project, ID: fmt.Sprintf("%s-%d", project, number), Number: number,
		State: state, Finished: state == "Done" || state == "Cancelled",
		SpecID: spec[0], SpecTitle: spec[1],
		Fields: append([]search.Field{field(search.FieldTitle, title)}, fields...),
	}
}

func specDoc(number int, title string, finished bool, fields ...search.Field) search.Document {
	return search.Document{
		Kind: search.Spec, Project: project, ID: fmt.Sprintf("%s-%d", project, number), Number: number,
		Finished: finished, Fields: append([]search.Field{field(search.FieldTitle, title)}, fields...),
	}
}

func field(name string, texts ...string) search.Field {
	return search.Field{Name: name, Texts: texts}
}
