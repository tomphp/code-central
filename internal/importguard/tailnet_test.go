// Tailscale stays inside the tailnet module's adapter.

package importguard

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const tailscale = "tailscale.com"

// Neither the Core nor the WASM Core links Tailscale, so the WASM build
// is unchanged by the tailnet (Spec code-central-1446).
func TestCoreDoesNotLinkTailscale(t *testing.T) {
	for _, pkg := range []string{"core", "cmd/corewasm"} {
		t.Run(pkg, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "../../"+pkg)
			cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list -deps %s: %v", pkg, err)
			}
			for _, dep := range strings.Fields(string(out)) {
				if isTailscale(dep) {
					t.Errorf("%s links %s; only tailnet/tailscaled may", pkg, dep)
				}
			}
		})
	}
}

// Only the tailnet module's adapter imports Tailscale, and only main
// imports the adapter.
func TestOnlyTheAdapterImportsTailscale(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}} {{join .Imports " "}}`, "../../...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		pkg, imports := fields[0], fields[1:]
		for _, imp := range imports {
			if isTailscale(imp) && pkg != module+"/tailnet/tailscaled" {
				t.Errorf("%s imports %s; only tailnet/tailscaled may", pkg, imp)
			}
			if imp == module+"/tailnet/tailscaled" && pkg != module+"/cmd/code-central" {
				t.Errorf("%s imports tailnet/tailscaled; only cmd/code-central may", pkg)
			}
		}
	}
}

func isTailscale(pkg string) bool {
	return pkg == tailscale || strings.HasPrefix(pkg, tailscale+"/")
}
