package api

// SubmitBugInput is submit_bug's input: the free text describing the bug,
// whose first line becomes the Ticket's title.
type SubmitBugInput struct {
	Text string `json:"text" desc:"The bug: what happens, what should happen and how to make it happen, in Markdown; its first line becomes the Ticket's title." required:"true"`
	// Draft saves the Bug as Draft, not Ready, so nothing is claimed
	// until the human moves it to Ready.
	Draft bool `json:"draft,omitempty" desc:"Save the Bug as Draft instead of Ready, so nothing is claimed until the human moves it to Ready."`
	// Full asks for the Ticket in place of its Acknowledgement.
	Full bool `json:"full,omitempty" desc:"Return the whole Ticket instead of the acknowledgement."`
}
