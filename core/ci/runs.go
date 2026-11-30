package ci

import (
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// NewlyPushed is how long after its push a pushed commit is still
// watched once its runs have all finished: GitHub may start a workflow
// after another has already finished.
const NewlyPushed = 5 * time.Minute

// WaitLimit is how long after its push a pushed commit is watched at
// most: one GitHub never starts a run for, say in a repository with no
// workflows, would otherwise be watched every 30 seconds for good.
const WaitLimit = 24 * time.Hour

// Keep is how long after it finished a CI Run is kept: older ones are
// pruned from the store on the CI Watcher's next report, and every read
// leaves them out from the moment they are due.
const Keep = 30 * 24 * time.Hour

// RerunLapse is how long a Re-run request waits for the run's new
// attempt: one GitHub refuses, say for a run too old to re-run, lapses,
// and the Ticket is CI failed again, with its failure options.
const RerunLapse = 10 * time.Minute

// UnavailableAfter is how long after its push a Ticket the CI gate
// holds may go without word of its CI before it is CI unavailable.
const UnavailableAfter = 10 * time.Minute

// Kept is runs without those finished more than Keep before now.
func Kept(runs []domain.CIRun, now time.Time) []domain.CIRun {
	return slices.DeleteFunc(runs, func(run domain.CIRun) bool {
		ended := RunEnded(run)
		return !ended.IsZero() && now.Sub(ended) > Keep
	})
}

// RunEnded is when a completed run finished, or, when the CI Provider
// gave no finish time, when it started; zero for an unfinished run.
func RunEnded(run domain.CIRun) time.Time {
	if run.Status != domain.CICompleted {
		return time.Time{}
	}
	if !run.Finished.IsZero() {
		return run.Finished
	}
	return run.Started
}

// CountsFor reports whether run counts towards commit's CI result: one
// of commit's runs that isn't ignored.
func CountsFor(run domain.CIRun, commit string) bool {
	return run.Commit == commit && !run.Ignored
}

// ResultOf is the CI result of commit from runs: running while any of
// its runs that aren't ignored is unfinished, or none is reported; failed
// if any concluded failure or timed out; else cancelled if any was
// cancelled, a lone cancelled run included; passed otherwise,
// skipped and neutral counting as passed. A re-run's latest attempt
// replaces its earlier ones.
func ResultOf(commit string, runs []domain.CIRun) api.CIResult {
	latest := CountedRuns(commit, runs)
	if len(latest) == 0 {
		return api.CIRunning
	}
	failed, cancelled := false, false
	for _, run := range latest {
		switch {
		case run.Status != domain.CICompleted:
			return api.CIRunning
		case run.Conclusion.Failed():
			failed = true
		case run.Conclusion.Cancelled():
			cancelled = true
		}
	}
	if failed {
		return api.CIFailed
	}
	if cancelled {
		return api.CICancelled
	}
	return api.CIPassed
}

// FailedRuns are the runs of commit, counted towards its CI result, that
// concluded failure or timed out.
func FailedRuns(commit string, runs []domain.CIRun) []domain.CIRun {
	var out []domain.CIRun
	for _, run := range CountedRuns(commit, runs) {
		if run.Status == domain.CICompleted && run.Conclusion.Failed() {
			out = append(out, run)
		}
	}
	return out
}

// RerunnableRuns are the runs of commit, counted towards its CI result,
// that failed or were cancelled: what a Re-run request covers.
func RerunnableRuns(commit string, runs []domain.CIRun) []domain.CIRun {
	var out []domain.CIRun
	for _, run := range CountedRuns(commit, runs) {
		if run.Status == domain.CICompleted && (run.Conclusion.Failed() || run.Conclusion.Cancelled()) {
			out = append(out, run)
		}
	}
	return out
}

// CountedRuns are the runs of commit that count towards its CI result,
// by run ID: those that aren't ignored, each at its latest attempt.
func CountedRuns(commit string, runs []domain.CIRun) map[int64]domain.CIRun {
	latest := map[int64]domain.CIRun{}
	for _, run := range runs {
		if !CountsFor(run, commit) {
			continue
		}
		if have, ok := latest[run.ID]; !ok || run.Attempt > have.Attempt {
			latest[run.ID] = run
		}
	}
	return latest
}
