package api_test

import (
	"encoding/json"
	"testing"

	"github.com/tomoram/code-central/api"
)

func TestAStoredClaudeAuthorIsReadAsTheAgent(t *testing.T) {
	for _, stored := range []string{`"claude"`, `"agent"`} {
		var a api.ChatAuthor
		if err := json.Unmarshal([]byte(stored), &a); err != nil || a != api.ChatFromAgent {
			t.Errorf("%s read as %q, %v; want the agent", stored, a, err)
		}
	}
}
