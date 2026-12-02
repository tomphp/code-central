// Package clonecheck checks a Managed Factory's clone (Spec
// code-central-1368) on the host that saves it: a git clone whose
// committed .mcp.json names the Project, as the Factory itself requires.
package clonecheck

import (
	"encoding/json"
	"fmt"
	"os/exec"

	"github.com/tomoram/code-central/client"
)

// Check is an api.ClonePathCheck: nil when path is a git clone whose
// committed .mcp.json names project, else why not.
func Check(path, project string) error {
	if exec.Command("git", "-C", path, "rev-parse", "--git-dir").Run() != nil {
		return fmt.Errorf("%s isn't a git clone", path)
	}
	committed, err := exec.Command("git", "-C", path, "show", "HEAD:./"+client.MCPFile).Output()
	if err != nil {
		return fmt.Errorf("%s has no committed %s", path, client.MCPFile)
	}
	doc := map[string]any{}
	if err := json.Unmarshal(committed, &doc); err != nil {
		return fmt.Errorf("the committed %s in %s isn't valid JSON: %v", client.MCPFile, path, err)
	}
	key, ok := client.KeyIn(doc)
	if !ok {
		return fmt.Errorf("the committed %s in %s names no Project", client.MCPFile, path)
	}
	if key != project {
		return fmt.Errorf("the committed %s in %s names Project %q, not %q", client.MCPFile, path, key, project)
	}
	return nil
}
