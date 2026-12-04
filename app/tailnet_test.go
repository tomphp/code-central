package app_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/app"
	"github.com/tomoram/code-central/tailnet"
)

// tailscaled is a tailnet.Client for a tailscaled serving addr, or absent
// when addr is "".
type tailscaled struct{ addr string }

const tailnetAddress = "laptop.tail1234.ts.net"

func (d tailscaled) Status(context.Context) (tailnet.Status, error) {
	if d.addr == "" {
		return tailnet.Status{}, errors.New("no tailscaled")
	}
	return tailnet.Status{BackendState: "Running", DNSName: tailnetAddress + ".", OwnerLogin: "zoe@example.com"}, nil
}

func (d tailscaled) ServeConfig(context.Context) (tailnet.ServeConfig, error) {
	return tailnet.ServeConfig{
		HTTPS: map[uint16]bool{443: true},
		Web:   map[string]map[string]string{tailnetAddress + ":443": {"/": "http://" + d.addr}},
	}, nil
}

func (d tailscaled) WatchBus(context.Context) (tailnet.Bus, error) {
	if d.addr == "" {
		return nil, errors.New("no tailscaled")
	}
	return quietBus(make(chan struct{})), nil
}

type quietBus chan struct{}

func (b quietBus) Next() error {
	<-b
	return errors.New("closed")
}

func (b quietBus) Close() error {
	close(b)
	return nil
}

func TestTheServiceRunsOnLoopbackWithTailscaleAbsent(t *testing.T) {
	t.Parallel()
	r, err := start(t, app.Options{Tailnet: tailscaled{}})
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
	r, err := start(t, app.Options{Addrs: []string{addr}, Tailnet: tailscaled{addr: addr}})
	if err != nil {
		t.Fatal(err)
	}
	waitForLog(t, r, "Tailnet: https://"+tailnetAddress+" for zoe@example.com\n")
	if got := status(t, addr, tailnetAddress, "zoe@example.com"); got != http.StatusOK {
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
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(r.stderr.String(), line) {
		if time.Now().After(deadline) {
			t.Fatalf("stderr %q, want the line %q", r.stderr, line)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
