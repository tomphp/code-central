package domain

// Parallel Turns: the most Claim Turns each of a Project's Factories runs
// at once, from MinParallelTurns to MaxParallelTurns.
const (
	MinParallelTurns     = 1
	MaxParallelTurns     = 20
	DefaultParallelTurns = 3
)

// ParallelTurnsInRange reports whether n is a Parallel Turns a Project may
// have.
func ParallelTurnsInRange(n int) bool {
	return n >= MinParallelTurns && n <= MaxParallelTurns
}

// ParallelTurnsOrDefault is the Project's Parallel Turns: the saved value,
// else DefaultParallelTurns, which also stands for a stored value outside
// the range.
func (p Project) ParallelTurnsOrDefault() int {
	if !ParallelTurnsInRange(p.ParallelTurns) {
		return DefaultParallelTurns
	}
	return p.ParallelTurns
}
