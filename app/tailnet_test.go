// The service follows the tailnet, and starts without it.

package app_test

import (
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/tomoram/code-central/app"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/tailnet/tailnettest"
)

const (
	tailnetAddress = "laptop.tail1234.ts.net"
	tailnetLogin   = "zoe@example.com"
)

func TestTheServiceRunsOnLoopbackWithTailscaleAbsent(t *testing.T) {
	t.Parallel()
	absent := tailnettest.New()
	absent.Stop()
	r, err := start(t, app.Options{Tailnet: absent})
	if err != nil {
		t.Fatal(err)
	}
	if got := status(t, r.bound[0], "", ""); got != http.StatusOK {
		t.Fatalf("loopback: %d", got)
	}
	waitForLog(t, r, "Tailnet: off (Tailscale is not installed or not running)\n")
}

func TestTheServiceAdmitsTheTailnetAddressOnceServeProxiesToItsPort(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	served := tailnettest.New()
	served.Set(tailnettest.Served(tailnetAddress, tailnetLogin, "http://"+addr))
	r, err := start(t, app.Options{Addrs: []string{addr}, Tailnet: served})
	if err != nil {
		t.Fatal(err)
	}
	waitForLog(t, r, "Tailnet: https://"+tailnetAddress+" for "+tailnetLogin+"\n")
	if got := status(t, addr, tailnetAddress, tailnetLogin); got != http.StatusOK {
		t.Fatalf("the Tailnet Login: %d", got)
	}
	if got := status(t, addr, tailnetAddress, "mallory@example.com"); got != http.StatusForbidden {
		t.Fatalf("another login: %d", got)
	}
}

// status is the status of GET /api/workflow on addr, sent with host as
// its Host, when not "", and login as tailscale serve names it.
func status(t *testing.T, addr, host, login string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/workflow", nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	if login != "" {
		req.Header.Set("Tailscale-User-Login", login)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func waitForLog(t *testing.T, r *running, line string) {
	t.Helper()
	codecentraltest.Eventually(t, func() bool { return strings.Contains(r.stderr.String(), line) },
		"stderr %q, want the line %q", r.stderr, line)
}
