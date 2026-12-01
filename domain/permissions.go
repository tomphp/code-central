package domain

import (
	"slices"
	"strings"
)

// Permissions (Spec code-central-1357): a Project setting of tool-neutral
// Permission Rules, an allow list and a deny list, that each Harness
// translates into its own flags.

// PermissionKind is what a Permission Rule covers.
type PermissionKind string

const (
	// PermissionWrite covers creating and editing files.
	PermissionWrite PermissionKind = "write"
	// PermissionRead covers reading files.
	PermissionRead PermissionKind = "read"
	// PermissionShell covers running commands.
	PermissionShell PermissionKind = "shell"
	// PermissionURL covers fetching from the web.
	PermissionURL PermissionKind = "url"
	// PermissionMCP covers an MCP server's tools.
	PermissionMCP PermissionKind = "mcp"
)

var permissionKinds = []PermissionKind{PermissionWrite, PermissionRead, PermissionShell, PermissionURL, PermissionMCP}

// shellPrefixMark ends a shell rule's argument that is a command prefix.
const shellPrefixMark = ":*"

// PermissionRule is one tool-neutral rule: a kind, and an argument that
// narrows it or is empty for the whole kind. A write or read path is
// relative to the Turn's working directory, with ** as a glob.
type PermissionRule struct {
	Kind     PermissionKind
	Argument string
}

// String is the rule as the human writes it, such as shell(git:*).
func (r PermissionRule) String() string {
	if r.Argument == "" {
		return string(r.Kind)
	}
	return string(r.Kind) + "(" + r.Argument + ")"
}

// ShellPrefix is the command prefix of a shell(<prefix>:*) rule, and
// whether the rule is one.
func (r PermissionRule) ShellPrefix() (string, bool) {
	if r.Kind != PermissionShell {
		return "", false
	}
	return strings.CutSuffix(r.Argument, shellPrefixMark)
}

// PermissionRuleError refuses a Permission Rule, naming it, the list it
// was in and its place there when there was one, and why.
type PermissionRuleError struct {
	List   string
	At     int
	Rule   string
	Reason string
}

func (e *PermissionRuleError) Error() string {
	in := ""
	if e.List != "" {
		in = " in the " + e.List + " list"
	}
	return `Permission Rule "` + e.Rule + `"` + in + " " + e.Reason
}

// ParsePermissionRule parses and checks one Permission Rule: the single
// check behind the setting, the add-one-rule operation and the denial
// Round's answers.
func ParsePermissionRule(text string) (PermissionRule, error) {
	text = strings.TrimSpace(text)
	refuse := func(reason string) (PermissionRule, error) {
		return PermissionRule{}, &PermissionRuleError{Rule: text, Reason: reason}
	}
	if text == "" {
		return refuse("is empty")
	}
	kind, argument, bracketed := strings.Cut(text, "(")
	if bracketed {
		var closed bool
		argument, closed = strings.CutSuffix(argument, ")")
		if !closed || !bracketsBalance(argument) {
			return refuse("has a bracket out of place")
		}
	} else if strings.Contains(text, ")") {
		return refuse("has a bracket out of place")
	}
	r := PermissionRule{Kind: PermissionKind(strings.TrimSpace(kind)), Argument: strings.TrimSpace(argument)}
	if !slices.Contains(permissionKinds, r.Kind) {
		return refuse("has an unknown kind; the kinds are write, read, shell, url and mcp")
	}
	if bracketed && r.Argument == "" {
		return refuse("has an empty argument; leave the brackets out to cover the whole kind")
	}
	if reason := r.argumentProblem(); reason != "" {
		return refuse(reason)
	}
	return r, nil
}

func (r PermissionRule) argumentProblem() string {
	switch r.Kind {
	case PermissionWrite, PermissionRead:
		if isAbsolutePath(r.Argument) {
			return "names an absolute path; give one relative to the worktree"
		}
	case PermissionShell:
		if prefix, ok := r.ShellPrefix(); ok && strings.TrimSpace(prefix) == "" {
			return "has an empty argument before :*"
		}
	case PermissionURL:
		if strings.ContainsAny(r.Argument, "/ \t") {
			return "takes a domain, such as go.dev, not a URL"
		}
	case PermissionMCP:
		if r.Argument == "" {
			return "needs a server: mcp(<server>) or mcp(<server>/<tool>)"
		}
		parts := strings.Split(r.Argument, "/")
		if len(parts) > 2 || slices.Contains(parts, "") || strings.ContainsAny(r.Argument, " \t") {
			return "takes a server or a server and tool: mcp(<server>) or mcp(<server>/<tool>)"
		}
	}
	return ""
}

func bracketsBalance(s string) bool {
	depth := 0
	for _, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0
}

func isAbsolutePath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "~") {
		return true
	}
	return len(p) >= 2 && p[1] == ':' && isASCIILetter(p[0])
}

func isASCIILetter(c byte) bool {
	return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

// Permissions is a Project's allow list and deny list of Permission
// Rules, each in the order given with repeats dropped.
type Permissions struct {
	Allow []PermissionRule
	Deny  []PermissionRule
}

// DefaultPermissions are what a Project with no stored Permissions reads:
// allow write, read and shell(git:*); deny shell(git push:*).
func DefaultPermissions() Permissions {
	return Permissions{
		Allow: []PermissionRule{{Kind: PermissionWrite}, {Kind: PermissionRead}, {Kind: PermissionShell, Argument: "git" + shellPrefixMark}},
		Deny:  []PermissionRule{{Kind: PermissionShell, Argument: "git push" + shellPrefixMark}},
	}
}

// ParsePermissions parses both lists, refusing the first bad rule with a
// PermissionRuleError naming its list.
func ParsePermissions(allow, deny []string) (Permissions, error) {
	var p Permissions
	var err error
	if p.Allow, err = parseRuleList("allow", allow); err != nil {
		return Permissions{}, err
	}
	if p.Deny, err = parseRuleList("deny", deny); err != nil {
		return Permissions{}, err
	}
	return p, nil
}

func parseRuleList(list string, texts []string) ([]PermissionRule, error) {
	var rules []PermissionRule
	for i, text := range texts {
		r, err := ParsePermissionRule(text)
		if err != nil {
			bad := err.(*PermissionRuleError)
			bad.List, bad.At = list, i
			return nil, bad
		}
		if !slices.Contains(rules, r) {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// Equal reports whether p and o hold the same rules in the same order.
func (p Permissions) Equal(o Permissions) bool {
	return slices.Equal(p.Allow, o.Allow) && slices.Equal(p.Deny, o.Deny)
}

// Allowing is p with r appended to its allow list, unless already there.
func (p Permissions) Allowing(r PermissionRule) Permissions {
	if !slices.Contains(p.Allow, r) {
		p.Allow = append(slices.Clip(p.Allow), r)
	}
	return p
}

// RuleTexts is each rule as the human writes it.
func RuleTexts(rules []PermissionRule) []string {
	texts := make([]string, len(rules))
	for i, r := range rules {
		texts[i] = r.String()
	}
	return texts
}

// PermissionsOrDefault is the Project's Permissions: the stored ones, else
// DefaultPermissions.
func (p Project) PermissionsOrDefault() Permissions {
	if p.Permissions == nil {
		return DefaultPermissions()
	}
	return *p.Permissions
}
