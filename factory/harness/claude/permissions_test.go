package claude_test

import (
	"context"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
	"github.com/tomoram/code-central/factory/harness"
)

func TestATurnsPermissionsBecomeClaudesToolFlagsWithCodeCentralAlwaysAllowed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		bypass      bool
		allow, deny []string
		wantAllow   string
		wantDeny    string
	}{
		"every kind": {
			allow: []string{"write", "write(src/**)", "read", "read(docs/**)", "shell", "shell(make test)", "shell(git:*)",
				"url", "url(go.dev)", "mcp(github)", "mcp(github/create_issue)"},
			deny: []string{"shell(git push:*)", "write(secrets/**)", "url(evil.example)", "mcp(github/delete_repo)"},
			wantAllow: "mcp__code-central,Edit,Write,Edit(src/**),Write(src/**),Read,Read(docs/**),Bash,Bash(make test),Bash(git:*)," +
				"WebFetch,WebFetch(domain:go.dev),mcp__github,mcp__github__create_issue",
			wantDeny: "Bash(git push:*),Edit(secrets/**),Write(secrets/**),WebFetch(domain:evil.example),mcp__github__delete_repo",
		},
		"bypassing permissions, the deny list still passed": {
			bypass: true, allow: []string{"write"}, deny: []string{"shell(git push:*)"},
			wantAllow: "mcp__code-central,Edit,Write", wantDeny: "Bash(git push:*)",
		},
		"none": {wantAllow: "mcp__code-central"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt := newTurnTest(t, options{bypass: tc.bypass})
			tt.h.Script("turn-1", factorytest.Result("success"))
			turn := tt.turn("turn-1")
			turn.Permissions = factorytest.Permissions(t, tc.allow, tc.deny)
			var leftOut []domain.PermissionRule
			turn.OnDenyLeftOut = func(rs []domain.PermissionRule) { leftOut = append(leftOut, rs...) }

			wantKind(t, tt.harness.Run(context.Background(), turn), harness.Done)

			c := tt.h.Calls()[0]
			if got, _ := c.Flag("--allowedTools"); got != tc.wantAllow {
				t.Errorf("--allowedTools %q\nwant %q", got, tc.wantAllow)
			}
			if got, _ := c.Flag("--disallowedTools"); got != tc.wantDeny {
				t.Errorf("--disallowedTools %q\nwant %q", got, tc.wantDeny)
			}
			if tc.wantDeny == "" && c.Has("--disallowedTools") {
				t.Errorf("claude got --disallowedTools with no deny rules: %q", c.Args)
			}
			if len(leftOut) != 0 {
				t.Errorf("claude left out the deny rules %v; it can express every kind", leftOut)
			}
		})
	}
}
