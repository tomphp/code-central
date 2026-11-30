package domain

// Parallel Turns: the most Claim Turns each of a Project's Factories runs
// at once, from MinParallelTurns to MaxParallelTurns.
const (
	MinParallelTurns     = 1
	MaxParallelTurns     = 20
	DefaultParallelTurns = 3
)

// ParallelTurnsOrDefault is the Project's Parallel Turns: the saved value,
// else DefaultParallelTurns.
func (p Project) ParallelTurnsOrDefault() int {
	if p.ParallelTurns == 0 {
		return DefaultParallelTurns
	}
	return p.ParallelTurns
}
