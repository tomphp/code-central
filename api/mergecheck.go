package api

// SetMergeCheckInput is the human's set_merge_check(on, full?): whether
// the Project's Factories run the Check Command on a real merge's tree
// before they advance a Base.
type SetMergeCheckInput struct {
	On bool `json:"on" desc:"Whether the Factory checks a real merge's tree with the Check Command before it advances the Base."`
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}
