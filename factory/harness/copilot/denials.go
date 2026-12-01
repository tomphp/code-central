// Denials: the calls copilot -p denied, and the Permission Rules that
// allow them (docs/research/copilot-cli.md).

package copilot

import (
	"encoding/json"
	"strings"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/harness"
)

// deniedCode is the error code of a tool.execution_complete for a call no
// --allow-tool allowed.
const deniedCode = "denied"

type denialRules struct{}

// Denials is how copilot's denied calls become Permission Rules.
func (*Harness) Denials() harness.DenialRules { return denialRules{} }

// Rule is the Permission Rule that allows the call: a shell command by
// its first word, an MCP server's tools by the server, and a file write,
// a file read or a fetch by its kind.
func (denialRules) Rule(d harness.Denial, _ string) (domain.PermissionRule, bool) {
	switch {
	case d.Tool == "bash":
		var in struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(d.Input, &in)
		r := domain.PermissionRule{Kind: domain.PermissionShell}
		if words := strings.Fields(in.Command); len(words) > 0 {
			r.Argument = words[0] + ":*"
		}
		return r, true
	case d.MCPServer != "":
		return domain.PermissionRule{Kind: domain.PermissionMCP, Argument: d.MCPServer}, true
	case d.Tool == "edit" || d.Tool == "create":
		return domain.PermissionRule{Kind: domain.PermissionWrite}, true
	case d.Tool == "view":
		return domain.PermissionRule{Kind: domain.PermissionRead}, true
	case d.Tool == "web_fetch":
		return domain.PermissionRule{Kind: domain.PermissionURL}, true
	}
	return domain.PermissionRule{}, false
}
