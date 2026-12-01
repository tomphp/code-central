package copilot

import "errors"

// Locate finds copilot with lookPath, which finds a program on PATH, and
// refuses one that can't take the Factory's prompts.
func Locate(lookPath func(name string) (string, bool)) (string, error) {
	path, ok := lookPath("copilot")
	if !ok {
		return "", errors.New("copilot isn't on PATH")
	}
	if err := refuseShim(path); err != nil {
		return "", err
	}
	return path, nil
}
