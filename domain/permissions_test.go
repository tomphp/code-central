package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAPermissionRuleOfEachKindParsesWithAndWithoutItsArgument(t *testing.T) {
	for text, want := range map[string]PermissionRule{
		"write":               {Kind: PermissionWrite},
		"write(src/**)":       {Kind: PermissionWrite, Argument: "src/**"},
		"read":                {Kind: PermissionRead},
		"read(docs/a.md)":     {Kind: PermissionRead, Argument: "docs/a.md"},
		"shell":               {Kind: PermissionShell},
		"shell(make test)":    {Kind: PermissionShell, Argument: "make test"},
		"shell(git push:*)":   {Kind: PermissionShell, Argument: "git push:*"},
		"url":                 {Kind: PermissionURL},
		"url(go.dev)":         {Kind: PermissionURL, Argument: "go.dev"},
		"mcp(github)":         {Kind: PermissionMCP, Argument: "github"},
		"mcp(github/get_pr)":  {Kind: PermissionMCP, Argument: "github/get_pr"},
		"  write( src/** )  ": {Kind: PermissionWrite, Argument: "src/**"},
	} {
		got, err := ParsePermissionRule(text)
		if err != nil || got != want {
			t.Errorf("%q parses as %+v, %v; want %+v", text, got, err, want)
		}
	}
}

func TestAPermissionRuleReadsBackAsItsText(t *testing.T) {
	for _, text := range []string{"write", "write(src/**)", "shell(git:*)", "mcp(github/get_pr)"} {
		r, err := ParsePermissionRule(text)
		if err != nil || r.String() != text {
			t.Errorf("%q reads back as %q, %v", text, r.String(), err)
		}
	}
}

func TestAShellRuleEndingInColonStarIsAPrefix(t *testing.T) {
	r, _ := ParsePermissionRule("shell(git push:*)")
	if prefix, ok := r.ShellPrefix(); !ok || prefix != "git push" {
		t.Errorf("shell(git push:*) prefix = %q, %v; want git push", prefix, ok)
	}
	r, _ = ParsePermissionRule("shell(make test)")
	if _, ok := r.ShellPrefix(); ok {
		t.Error("shell(make test) is a prefix, want an exact command")
	}
}

func TestAMalformedPermissionRuleIsRefusedNamingTheRuleAndTheReason(t *testing.T) {
	for text, reason := range map[string]string{
		"":                    "empty",
		"edit(src)":           "unknown kind",
		"Write":               "unknown kind",
		"write()":             "empty argument",
		"shell(:*)":           "empty argument",
		"mcp":                 "needs a server",
		"mcp(/tool)":          "server",
		"mcp(github/)":        "tool",
		"mcp(a/b/c)":          "server",
		"write(/etc/passwd)":  "absolute",
		"read(~/notes)":       "absolute",
		`write(C:\src)`:       "absolute",
		"write(src":           "bracket",
		"write src)":          "bracket",
		"write(src))":         "bracket",
		"write(src)x":         "bracket",
		"shell(echo (a)":      "bracket",
		"url(https://go.dev)": "domain",
	} {
		_, err := ParsePermissionRule(text)
		if err == nil || !strings.Contains(err.Error(), reason) || !strings.Contains(err.Error(), `"`+strings.TrimSpace(text)+`"`) {
			t.Errorf("%q: %v, want refused naming the rule and %q", text, err, reason)
		}
	}
}

func TestAPermissionsListKeepsItsOrderAndDropsRepeats(t *testing.T) {
	p, err := ParsePermissions([]string{"shell(git:*)", "write", "shell(git:*)", " write "}, []string{"url", "url"})
	if err != nil {
		t.Fatal(err)
	}
	if got := RuleTexts(p.Allow); !slices.Equal(got, []string{"shell(git:*)", "write"}) {
		t.Errorf("allow = %v, want shell(git:*), write", got)
	}
	if got := RuleTexts(p.Deny); !slices.Equal(got, []string{"url"}) {
		t.Errorf("deny = %v, want url", got)
	}
}

func TestParsingPermissionsRefusesTheFirstBadRuleSayingWhichList(t *testing.T) {
	_, err := ParsePermissions([]string{"write"}, []string{"url", "nope", "edit"})
	var bad *PermissionRuleError
	if !errors.As(err, &bad) || bad.List != "deny" || bad.At != 1 || bad.Rule != "nope" {
		t.Fatalf("%v, want the deny list's nope refused", err)
	}
}

func TestAProjectWithNoStoredPermissionsReadsTheDefaults(t *testing.T) {
	p := Project{}.PermissionsOrDefault()
	if !slices.Equal(RuleTexts(p.Allow), []string{"write", "read", "shell(git:*)"}) || !slices.Equal(RuleTexts(p.Deny), []string{"shell(git push:*)"}) {
		t.Errorf("defaults = %v deny %v", RuleTexts(p.Allow), RuleTexts(p.Deny))
	}
	stored := Permissions{Allow: []PermissionRule{{Kind: PermissionRead}}}
	if got := (Project{Permissions: &stored}).PermissionsOrDefault(); !got.Equal(stored) {
		t.Errorf("stored reads %+v, want %+v", got, stored)
	}
}

func TestAllowingARuleAppendsItOnceToTheAllowList(t *testing.T) {
	p := DefaultPermissions()
	url := PermissionRule{Kind: PermissionURL, Argument: "go.dev"}
	once := p.Allowing(url)
	twice := once.Allowing(url)
	if !slices.Equal(RuleTexts(twice.Allow), []string{"write", "read", "shell(git:*)", "url(go.dev)"}) {
		t.Errorf("allow = %v", RuleTexts(twice.Allow))
	}
	if len(p.Allow) != 3 {
		t.Errorf("the original was changed: %v", RuleTexts(p.Allow))
	}
}
