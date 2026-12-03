package core_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// Each CI view names the CI Provider its CI Watcher watches, the Home's
// filled in from its Push remote when none is stored (code-central-1412).

func azureHomeWithGitHubInfra(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.work(t, domain.Ready) // acme-2
	f.pushRemote(t, "https://dev.azure.com/acme/shop/_git/web")
	f.addRepository(t, api.AddRepositoryInput{Name: "infra", CloneURL: "git@github.com:acme/infra.git"})
	if _, err := f.core.SetCITracking(human, "acme", api.SetCITrackingInput{Tracking: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.core.SetLandingMethod(human, "acme", api.SetLandingMethodInput{Method: gate.Method, Push: gate.Push, Remote: gate.Remote}); err != nil {
		t.Fatal(err)
	}
	f.moveTo(t, 2, domain.Accepted)
	for _, c := range []api.ReportPushedCommitInput{{Ticket: "acme-2", Commit: "aaa111"}, {Ticket: "acme-2", Commit: "bbb222", Repository: "infra"}} {
		if _, err := f.core.ReportPushedCommit(ctx, "acme", c); err != nil {
			t.Fatal(err)
		}
	}
	runs := []api.CIRunView{
		{ID: 1, Attempt: 1, Workflow: "web", Commit: "aaa111", Status: domain.CIInProgress, URL: "https://dev.azure.com/acme/shop/_build/results?buildId=1", Ticket: "acme-2"},
		{Repository: "infra", ID: 2, Attempt: 1, Workflow: "ci.yml", Commit: "bbb222", Status: domain.CIInProgress, URL: "https://github.com/acme/infra/actions/runs/2", Ticket: "acme-2"},
	}
	if _, err := f.core.ReportCIRuns(ctx, "acme", api.ReportCIRunsInput{Runs: runs}); err != nil {
		t.Fatal(err)
	}
	return f
}

func providersOf(runs []api.CIRunView) map[string]domain.CIProvider {
	out := map[string]domain.CIProvider{}
	for _, r := range runs {
		out[r.Repository] = r.Provider
	}
	return out
}

func wantRunProviders(t *testing.T, runs []api.CIRunView) {
	t.Helper()
	got := providersOf(runs)
	if len(got) != 2 || got[""] != domain.CIAzurePipelines || got["infra"] != domain.CIGitHubActions {
		t.Fatalf("run providers %v, want the Home's azure_pipelines and infra's github_actions", got)
	}
}

func TestTheCIViewNamesTheProviderAnAzureReposPushRemoteFillsIn(t *testing.T) {
	f := azureHomeWithGitHubInfra(t)
	v, err := f.core.CIOverview(ctx, api.CIOverviewInput{Project: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	if got := v.Projects[0]; got.Provider != domain.CIAzurePipelines || got.ProjectURL != "https://dev.azure.com/acme/shop" {
		t.Fatalf("CI view watches %s %q, want the Push remote's Azure DevOps project", got.Provider, got.ProjectURL)
	}
	var runs []api.CIRunView
	for _, r := range v.Runs {
		runs = append(runs, r.CIRunView)
	}
	wantRunProviders(t, runs)
}

func TestATicketsRunsNameTheirRepositorysProvider(t *testing.T) {
	f := azureHomeWithGitHubInfra(t)
	v, err := f.core.GetTicket(ctx, "acme", whole("acme-2"))
	if err != nil {
		t.Fatal(err)
	}
	wantRunProviders(t, v.CIRuns)
}

func TestReportedRunsNameTheirRepositorysProvider(t *testing.T) {
	f := azureHomeWithGitHubInfra(t)
	run := api.CIRunView{ID: 1, Attempt: 1, Workflow: "web", Commit: "aaa111", Status: domain.CIInProgress, URL: "https://dev.azure.com/acme/shop/_build/results?buildId=1", Ticket: "acme-2"}
	v, err := f.core.ReportCIRuns(ctx, "acme", api.ReportCIRunsInput{Runs: []api.CIRunView{run}, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := v.Record.Runs[0].Provider; got != domain.CIAzurePipelines {
		t.Fatalf("reported run's provider %q", got)
	}
}
