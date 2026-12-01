package copilot

import (
	"slices"
	"strings"

	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/domain"
)

// subcommandTools are the commands copilot names with their first
// subcommand, so that a shell rule can say "git push" but not "make test".
var subcommandTools = []string{"git", "gh", "npm", "pnpm", "yarn", "cargo", "go", "pip", "mvn", "gradle", "dotnet"}

// permissionFlags are the --allow-tool and --deny-tool flags for p, Code
// Central's server always allowed: an allow rule copilot can't express
// is passed as the broader rule it can, and a deny rule is left out.
func permissionFlags(p domain.Permissions) (args []string, leftOut []domain.PermissionRule) {
	args = []string{"--allow-tool", client.ServerName}
	for _, r := range p.Allow {
		rules, _ := toolRules(r)
		for _, rule := range rules {
			args = append(args, "--allow-tool", rule)
		}
	}
	for _, r := range p.Deny {
		rules, exact := toolRules(r)
		if !exact {
			leftOut = append(leftOut, r)
			continue
		}
		for _, rule := range rules {
			args = append(args, "--deny-tool", rule)
		}
	}
	return args, leftOut
}

// toolRules are r in copilot's rule syntax, and whether they cover all r
// does: a rule copilot matches more broadly, as a path by its trailing
// components, still covers it.
func toolRules(r domain.PermissionRule) (rules []string, covers bool) {
	switch r.Kind {
	case domain.PermissionShell:
		return shellRule(r)
	case domain.PermissionURL:
		if r.Argument == "" {
			return []string{"url"}, true
		}
		return []string{"url(" + r.Argument + ")", "url(http://" + r.Argument + ")"}, true
	case domain.PermissionMCP:
		server, tool, scoped := strings.Cut(r.Argument, "/")
		if scoped {
			return []string{server + "(" + tool + ")"}, true
		}
		return []string{server}, true
	}
	return []string{r.String()}, true
}

// shellRule is r as copilot names a command: by its first word, or by its
// first two for a command copilot names with its subcommand. Either
// covers every invocation, so a longer prefix or command is named by its
// first words, which don't cover it.
func shellRule(r domain.PermissionRule) ([]string, bool) {
	prefix, isPrefix := r.ShellPrefix()
	if !isPrefix {
		prefix = r.Argument
	}
	words := strings.Fields(prefix)
	switch {
	case len(words) == 0:
		return []string{"shell"}, true
	case len(words) == 1 && isPrefix:
		return []string{"shell(" + words[0] + ":*)"}, true
	}
	named := 1
	if slices.Contains(subcommandTools, words[0]) {
		named = 2
	}
	return []string{"shell(" + strings.Join(words[:min(named, len(words))], " ") + ")"}, len(words) <= named
}
