package copilot_test

import (
	"context"
	"slices"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
	"github.com/tomoram/code-central/factory/harness"
)

func TestATurnsPermissionsBecomeCopilotsToolFlagsWithCodeCentralAlwaysAllowed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		bypass      bool
		allow, deny []string
		wantAllow   []string
		wantDeny    []string
		wantLeftOut []string
	}{
		"every kind": {
			allow: []string{"write", "write(src/**)", "read(docs/**)", "shell", "shell(git:*)", "shell(git push:*)",
				"url", "url(go.dev)", "mcp(github)", "mcp(github/create_issue)"},
			deny: []string{"shell(rm:*)", "shell(gh pr:*)", "shell(git status)", "write(secrets/**)", "url(evil.example)", "mcp(github/delete_repo)"},
			wantAllow: []string{"code-central", "write", "write(src/**)", "read(docs/**)", "shell", "shell(git:*)", "shell(git push)",
				"url", "url(go.dev)", "url(http://go.dev)", "github", "github(create_issue)"},
			wantDeny: []string{"shell(rm:*)", "shell(gh pr)", "shell(git status)", "write(secrets/**)",
				"url(evil.example)", "url(http://evil.example)", "github(delete_repo)"},
		},
		"bypassing permissions, the deny list still passed": {
			bypass: true, allow: []string{"shell(git:*)"}, deny: []string{"shell(git push:*)"},
			wantAllow: []string{"code-central", "shell(git:*)"}, wantDeny: []string{"shell(git push)"},
		},
		"commands copilot can't name, allowed by their first words and left out of the deny list": {
			allow:     []string{"shell(make test)", "shell(npm run build:*)"},
			deny:      []string{"shell(npm run build:*)", "shell(make clean)", "shell(rm -rf /)", "shell(git push:*)"},
			wantAllow: []string{"code-central", "shell(make)", "shell(npm run)"}, wantDeny: []string{"shell(git push)"},
			wantLeftOut: []string{"shell(npm run build:*)", "shell(make clean)", "shell(rm -rf /)"},
		},
		"none": {wantAllow: []string{"code-central"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{bypass: tc.bypass})
			tt.h.Script("turn-1", factorytest.CopilotResult(0))
			turn := tt.turn("turn-1")
			turn.Permissions = factorytest.Permissions(t, tc.allow, tc.deny)
			var leftOut []string
			turn.OnDenyLeftOut = func(rs []domain.PermissionRule) { leftOut = append(leftOut, domain.RuleTexts(rs)...) }

			wantKind(t, tt.harness.Run(context.Background(), turn), harness.Done)

			c := tt.call(t)
			if got := c.Values("--allow-tool"); !slices.Equal(got, tc.wantAllow) {
				t.Errorf("--allow-tool %q\nwant %q", got, tc.wantAllow)
			}
			if got := c.Values("--deny-tool"); !slices.Equal(got, tc.wantDeny) {
				t.Errorf("--deny-tool %q\nwant %q", got, tc.wantDeny)
			}
			if !slices.Equal(leftOut, tc.wantLeftOut) {
				t.Errorf("left out %q, want %q", leftOut, tc.wantLeftOut)
			}
		})
	}
}
