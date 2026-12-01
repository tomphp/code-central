package factory_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
)

const defaultAllowedTools = "mcp__code-central,Edit,Write,Read,Bash(git:*)"

func wantToolFlags(t *testing.T, c factorytest.Call, allowed, disallowed string) {
	t.Helper()
	if got, _ := c.Flag("--allowedTools"); got != allowed {
		t.Errorf("--allowedTools %q\nwant %q", got, allowed)
	}
	if got, _ := c.Flag("--disallowedTools"); got != disallowed {
		t.Errorf("--disallowedTools %q\nwant %q", got, disallowed)
	}
}

func TestTheProjectsPermissionsAndCheckCommandsReachAClaimsStartAndResume(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.SetPermissions([]string{"write", "shell(go:*)"}, []string{"shell(rm:*)"})
	h.SetCheckCommand("make check")
	home := "npm test"
	if _, err := h.Human().EditRepository(context.Background(), h.Project, api.EditRepositoryInput{Name: h.Project, CheckCommand: &home}); err != nil {
		t.Fatal(err)
	}
	id := h.ReadyTicket("Ask first")
	h.Script(id, factorytest.PostRound("Which colour?"), factorytest.Result("success"))
	r := h.Start()
	h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")

	h.Script(id, factorytest.Finish("Painted it blue."), factorytest.Result("success"))
	h.Answer(id, "Blue")
	r.Poll()
	h.WantState(id, domain.InReview)

	for _, c := range h.WantCalls(2) {
		wantToolFlags(t, c, "mcp__code-central,Edit,Write,Bash(go:*),Bash(make check),Bash(npm test)", "Bash(rm:*)")
	}
}

func TestAChangeToThePermissionsBetweenPollsReachesTheNextTurn(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Ask first")
	h.Script(id, factorytest.PostRound("Which colour?"), factorytest.Result("success"))
	r := h.Start()
	h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")

	h.SetPermissions([]string{"shell(make:*)"}, []string{"shell(curl:*)"})
	h.Script(id, factorytest.Finish("Painted it blue."), factorytest.Result("success"))
	h.Answer(id, "Blue")
	r.Poll()
	h.WantState(id, domain.InReview)

	calls := h.WantCalls(2)
	wantToolFlags(t, calls[0], defaultAllowedTools, "Bash(git push:*)")
	wantToolFlags(t, calls[1], "mcp__code-central,Bash(make:*)", "Bash(curl:*)")
}

func TestTheChatTurnIsGivenTheProjectsPermissions(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.SetPermissions([]string{"read"}, []string{"shell(rm:*)"})
	h.Start()

	h.SendChat("What does this Project do?")
	h.WaitForReply()

	wantToolFlags(t, chatCalls(h)[0], "mcp__code-central,Read", "Bash(rm:*)")
}

func TestAClaimsAllowedToolsFromBeforePermissionsAreIgnored(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Cut off")
	h.Script(id, factorytest.Wait())
	r := h.Start()
	h.WantCalls(1)
	r.StopKeepingClaims()
	doc := stateDoc(t, h)
	for _, c := range doc["claims"].([]any) {
		c := c.(map[string]any)
		delete(c, "allowed")
		c["allowed_tools"] = []string{"shell(rm:*)"}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.StateFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}

	h.Script(id, factorytest.Finish("Done."), factorytest.Result("success"))
	h.Start()
	h.WantState(id, domain.InReview)

	wantToolFlags(t, lastCall(h, id), defaultAllowedTools, "Bash(git push:*)")
}

func TestDenyRulesCopilotCantExpressAreLoggedOnceForEachChangeOfThePermissions(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.SetPermissions(nil, []string{"shell(make clean)", "shell(git push:*)"})
	first := h.ReadyTicket("First")
	second := h.ReadyTicket("Second")
	h.Script(first, factorytest.Finish("Done."), factorytest.CopilotResult(0))
	h.Script(second, factorytest.Finish("Done."), factorytest.CopilotResult(0))
	r := h.Start("--harness", "copilot")
	h.WantState(first, domain.InReview)
	h.WantState(second, domain.InReview)

	h.SetPermissions(nil, []string{"shell(npm run build:*)"})
	third := h.ReadyTicket("Third")
	h.Script(third, factorytest.Finish("Done."), factorytest.CopilotResult(0))
	r.Poll()
	h.WantState(third, domain.InReview)

	if got := leftOutLines(r.Stdout()); !slices.Equal(got, []string{
		"copilot can't express the deny rules shell(make clean), so they are left out of its Turns",
		"copilot can't express the deny rules shell(npm run build:*), so they are left out of its Turns",
	}) {
		t.Errorf("logged %q; want each change's left-out rules once\n%s", got, r.Stdout())
	}
	if got := lastCall(h, first).Values("--deny-tool"); !slices.Equal(got, []string{"shell(git push)"}) {
		t.Errorf("--deny-tool %q, want the rule copilot can express", got)
	}
}

func leftOutLines(out string) []string {
	var lines []string
	for line := range strings.SplitSeq(out, "\n") {
		if _, after, ok := strings.Cut(line, "copilot can't express"); ok {
			lines = append(lines, "copilot can't express"+after)
		}
	}
	return lines
}
