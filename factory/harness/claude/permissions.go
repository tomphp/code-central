package claude

import (
	"strings"

	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/domain"
)

// codeCentralTools allows every tool of Code Central's MCP server.
const codeCentralTools = "mcp__" + client.ServerName

// permissionFlags are the --allowedTools and --disallowedTools for p,
// Code Central's tools always allowed. Claude can express every Permission
// Rule, so no deny rule is left out.
func permissionFlags(p domain.Permissions) []string {
	args := []string{"--allowedTools", strings.Join(append([]string{codeCentralTools}, toolRules(p.Allow)...), ",")}
	if len(p.Deny) > 0 {
		args = append(args, "--disallowedTools", strings.Join(toolRules(p.Deny), ","))
	}
	return args
}

func toolRules(rules []domain.PermissionRule) []string {
	var out []string
	for _, r := range rules {
		out = append(out, toolRule(r)...)
	}
	return out
}

// toolRule is r in claude's rule syntax; a write rule is both Edit and
// Write, the two tools that change files.
func toolRule(r domain.PermissionRule) []string {
	scoped := func(tool, prefix string) string {
		if r.Argument == "" {
			return tool
		}
		return tool + "(" + prefix + r.Argument + ")"
	}
	switch r.Kind {
	case domain.PermissionWrite:
		return []string{scoped("Edit", ""), scoped("Write", "")}
	case domain.PermissionRead:
		return []string{scoped("Read", "")}
	case domain.PermissionShell:
		return []string{scoped("Bash", "")}
	case domain.PermissionURL:
		return []string{scoped("WebFetch", "domain:")}
	case domain.PermissionMCP:
		return []string{"mcp__" + strings.ReplaceAll(r.Argument, "/", "__")}
	}
	return nil
}
