package claude

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/harness"
)

type denialRules struct{}

// Denials is how claude's denied calls become Permission Rules.
func (*Harness) Denials() harness.DenialRules { return denialRules{} }

// Rule is the Permission Rule that allows the call: a Bash command
// exactly, a file tool on its path in dir, WebFetch on its domain and an
// MCP tool by its server and name.
func (denialRules) Rule(d harness.Denial, dir string) (domain.PermissionRule, bool) {
	var in struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		URL          string `json:"url"`
	}
	_ = json.Unmarshal(d.Input, &in)
	switch d.Tool {
	case "Bash":
		return shellRule(in.Command), true
	case "Edit", "Write", "NotebookEdit":
		return pathRule(domain.PermissionWrite, in.FilePath+in.NotebookPath, dir), true
	case "Read":
		return pathRule(domain.PermissionRead, in.FilePath, dir), true
	case "WebFetch":
		r := domain.PermissionRule{Kind: domain.PermissionURL}
		if u, err := url.Parse(in.URL); err == nil {
			r.Argument = u.Hostname()
		}
		return r, true
	}
	if name, ok := strings.CutPrefix(d.Tool, "mcp__"); ok {
		return domain.PermissionRule{Kind: domain.PermissionMCP, Argument: strings.Replace(name, "__", "/", 1)}, true
	}
	return domain.PermissionRule{}, false
}

// shellRule is shell on command exactly or, where the rule can't name it
// exactly, on its first word, or else the whole kind.
func shellRule(command string) domain.PermissionRule {
	first, _, _ := strings.Cut(strings.TrimSpace(command), " ")
	candidates := []string{first + ":*"}
	if !strings.HasSuffix(command, ":*") {
		candidates = append([]string{command}, candidates...)
	}
	for _, arg := range candidates {
		r, err := domain.ParsePermissionRule(domain.PermissionRule{Kind: domain.PermissionShell, Argument: arg}.String())
		if err == nil {
			return r
		}
	}
	return domain.PermissionRule{Kind: domain.PermissionShell}
}

// pathRule is kind on path relative to dir, or the whole kind for a path
// outside dir or one the rule can't name.
func pathRule(kind domain.PermissionKind, path, dir string) domain.PermissionRule {
	whole := domain.PermissionRule{Kind: kind}
	if path == "" {
		return whole
	}
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return whole
		}
		path = rel
	}
	path = filepath.ToSlash(filepath.Clean(path))
	if path == "." || path == ".." || strings.HasPrefix(path, "../") {
		return whole
	}
	r, err := domain.ParsePermissionRule(domain.PermissionRule{Kind: kind, Argument: path}.String())
	if err != nil {
		return whole
	}
	return r
}
