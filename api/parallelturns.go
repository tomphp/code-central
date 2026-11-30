package api

// SetParallelTurnsInput is the human's set_parallel_turns(parallel_turns,
// full?): the most Claim Turns each of the Project's Factories runs at once.
type SetParallelTurnsInput struct {
	ParallelTurns int `json:"parallel_turns" required:"true" desc:"The most Claim Turns each Factory runs at once, from 1 to 20."`
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}
