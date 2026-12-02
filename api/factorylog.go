package api

// FactoryLogLine is one line of a Project's Factory Log as its stream
// sends it: Seq counts the lines the Log has taken, from 1.
type FactoryLogLine struct {
	Seq  int    `json:"seq"`
	Line string `json:"line"`
}
