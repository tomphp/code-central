package cli_test

import "testing"

func TestCopilotMCPPrintsTheServerAtTheServiceURL(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"set":            {map[string]string{"CODE_CENTRAL_URL": "http://127.0.0.1:9", "CODE_CENTRAL_PROJECT": "acme"}, `{"mcpServers":{"code-central":{"type":"http","url":"http://127.0.0.1:9/p/acme/mcp"}}}` + "\n"},
		"trailing slash": {map[string]string{"CODE_CENTRAL_URL": "http://127.0.0.1:9/", "CODE_CENTRAL_PROJECT": "acme"}, `{"mcpServers":{"code-central":{"type":"http","url":"http://127.0.0.1:9/p/acme/mcp"}}}` + "\n"},
		"unset":          {map[string]string{"CODE_CENTRAL_PROJECT": "acme"}, `{"mcpServers":{"code-central":{"type":"http","url":"http://localhost:7733/p/acme/mcp"}}}` + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := run(t, tc.env, "", "copilot-mcp")
			if r.code != 0 || r.stdout != tc.want {
				t.Fatalf("exit %d, stdout %q, want %q", r.code, r.stdout, tc.want)
			}
		})
	}
}

func TestCopilotMCPNeedsAProject(t *testing.T) {
	t.Parallel()
	if r := run(t, nil, "", "copilot-mcp"); r.code == 0 {
		t.Fatalf("exit 0, stdout %q", r.stdout)
	}
}
