package client

import (
	"encoding/json"
	"strings"
)

// MCPConfig is the MCP config holding the code-central server for project,
// at the service getenv names: what Copilot CLI takes with
// --additional-mcp-config, since it expands no variables in .mcp.json.
func MCPConfig(project string, getenv func(string) string) string {
	b, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			ServerName: map[string]any{
				"type": "http",
				"url":  strings.TrimRight(ServiceURL(getenv), "/") + "/p/" + project + "/mcp",
			},
		},
	})
	return string(b)
}
