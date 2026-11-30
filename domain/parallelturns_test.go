package domain

import "testing"

func TestParallelTurnsReadsTheSavedValueInRangeElseThree(t *testing.T) {
	for saved, want := range map[int]int{0: 3, 1: 1, 20: 20, 7: 7, -2: 3, 21: 3} {
		if got := (Project{ParallelTurns: saved}).ParallelTurnsOrDefault(); got != want {
			t.Errorf("saved %d reads %d, want %d", saved, got, want)
		}
	}
}
