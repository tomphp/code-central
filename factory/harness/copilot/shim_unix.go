//go:build unix

package copilot

// refuseShim refuses a copilot that can't take the Factory's prompts:
// any copilot will do on Unix.
func refuseShim(string) error { return nil }
