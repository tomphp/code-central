package copilot

import (
	"os"
	"path/filepath"
)

// writeInstructions writes systemPrompt as the instructions file in dir,
// the one layout copilot reads from a folder COPILOT_CUSTOM_INSTRUCTIONS_DIRS
// names (docs/research/copilot-cli.md, fact 12). It is written before
// every Turn, so a resumed session runs with its Claim's prompt as it is.
func writeInstructions(dir, systemPrompt string) error {
	path := filepath.Join(dir, ".github", "instructions", "code-central.instructions.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(systemPrompt), 0o600)
}
