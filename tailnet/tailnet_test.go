package tailnet_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/tailnet"
)

const (
	port    = 7733
	address = "laptop.tail1234.ts.net"
	login   = "tom@example.com"
)

var on = tailnet.State{On: true, Address: address, Login: login}

func off(r tailnet.Reason) tailnet.State { return tailnet.State{Reason: r} }

// served is a running, logged-in node whose Serve config proxies HTTPS
// on its Tailnet Address to the service's port.
func served() (tailnet.Status, tailnet.ServeConfig) {
	return tailnet.Status{BackendState: "Running", DNSName: address + ".", OwnerLogin: login},
		serveTo(address, "http://127.0.0.1:7733")
}

func serveTo(host, proxy string) tailnet.ServeConfig {
	return tailnet.ServeConfig{
		HTTPS: map[uint16]bool{443: true},
		Web:   map[string]map[string]string{host + ":443": {"/": proxy}},
	}
}

func TestTheStateNamesWhyTheTailnetIsOff(t *testing.T) {
	cases := []struct {
		name  string
		setup func(s *tailnet.Status, sc *tailnet.ServeConfig)
		want  tailnet.State
	}{
		{"served to this port", func(*tailnet.Status, *tailnet.ServeConfig) {}, on},
		{"logged out", func(s *tailnet.Status, _ *tailnet.ServeConfig) { s.BackendState = "NeedsLogin" }, off(tailnet.LoggedOut)},
		{"awaiting machine approval", func(s *tailnet.Status, _ *tailnet.ServeConfig) { s.BackendState = "NeedsMachineAuth" }, off(tailnet.LoggedOut)},
		{"stopped", func(s *tailnet.Status, _ *tailnet.ServeConfig) { s.BackendState = "Stopped" }, off(tailnet.NotRunning)},
		{"tagged", func(s *tailnet.Status, _ *tailnet.ServeConfig) {
			s.Tags, s.OwnerLogin = []string{"tag:server"}, ""
		}, off(tailnet.Tagged)},
		{"no Serve config", func(_ *tailnet.Status, sc *tailnet.ServeConfig) { *sc = tailnet.ServeConfig{} }, off(tailnet.NoServe)},
		{"Serve on a different port", func(_ *tailnet.Status, sc *tailnet.ServeConfig) {
			*sc = serveTo(address, "http://127.0.0.1:8080")
		}, off(tailnet.NoServe)},
		{"Serve to another host", func(_ *tailnet.Status, sc *tailnet.ServeConfig) {
			*sc = serveTo(address, "http://192.168.1.5:7733")
		}, off(tailnet.NoServe)},
		{"Serve over plain HTTP", func(_ *tailnet.Status, sc *tailnet.ServeConfig) { sc.HTTPS = nil }, off(tailnet.NoServe)},
		{"Serve under a path", func(_ *tailnet.Status, sc *tailnet.ServeConfig) {
			sc.Web[address+":443"] = map[string]string{"/cc": "http://127.0.0.1:7733"}
		}, off(tailnet.NoServe)},
		{"Serve for an old name", func(_ *tailnet.Status, sc *tailnet.ServeConfig) {
			*sc = serveTo("old-laptop.tail1234.ts.net", "http://127.0.0.1:7733")
		}, off(tailnet.NoServe)},
		{"Serve to localhost", func(_ *tailnet.Status, sc *tailnet.ServeConfig) { *sc = serveTo(address, "localhost:7733") }, on},
		{"Serve to the bare port", func(_ *tailnet.Status, sc *tailnet.ServeConfig) { *sc = serveTo(address, "7733") }, on},
		{"Serve to IPv6 loopback", func(_ *tailnet.Status, sc *tailnet.ServeConfig) { *sc = serveTo(address, "http://[::1]:7733/") }, on},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			s, sc := served()
			c.setup(&s, &sc)
			f.set(s, sc)
			n, _ := start(t, f)
			waitFor(t, n, c.want)
		})
	}
}

func TestTheTailnetIsOffUntilTailscaleStarts(t *testing.T) {
	f := newFake()
	f.stop()
	n, log := start(t, f)
	waitFor(t, n, off(tailnet.NotRunning))

	f.set(served())
	f.start()
	waitFor(t, n, on)
	wantLog(t, log, "Tailnet: off (Tailscale is not installed or not running)", "Tailnet: https://"+address+" for "+login)
}

func TestTheTailnetFollowsARename(t *testing.T) {
	f := newFake()
	f.set(served())
	n, log := start(t, f)
	waitFor(t, n, on)

	renamed := "phone-friendly.tail1234.ts.net"
	f.set(tailnet.Status{BackendState: "Running", DNSName: renamed + ".", OwnerLogin: login}, serveTo(renamed, "http://127.0.0.1:7733"))
	f.notify()
	waitFor(t, n, tailnet.State{On: true, Address: renamed, Login: login})
	wantLog(t, log, "Tailnet: https://"+address+" for "+login, "Tailnet: https://"+renamed+" for "+login)
}

// The bus says nothing when the Serve config changes, so the module
// looks again on each recheck.
func TestTheTailnetSeesServeTurnedOnAtTheNextRecheck(t *testing.T) {
	f := newFake()
	s, sc := served()
	f.set(s, tailnet.ServeConfig{})
	n, _ := start(t, f)
	waitFor(t, n, off(tailnet.NoServe))

	f.set(s, sc)
	f.recheck <- time.Now()
	waitFor(t, n, on)
}

func TestTheTailnetFollowsTheBusDroppingAndReturning(t *testing.T) {
	f := newFake()
	f.set(served())
	n, log := start(t, f)
	waitFor(t, n, on)

	f.stop()
	waitFor(t, n, off(tailnet.NotRunning))
	f.start()
	waitFor(t, n, on)
	wantLog(t, log,
		"Tailnet: https://"+address+" for "+login,
		"Tailnet: off (Tailscale is not installed or not running)",
		"Tailnet: https://"+address+" for "+login)
}

func TestAStateNotifiesOnlyWhenItChanges(t *testing.T) {
	f := newFake()
	f.set(served())
	n, log := start(t, f)
	_, changed := n.Watch()
	waitFor(t, n, on)
	select {
	case <-changed:
	default:
		t.Fatal("the first State did not notify")
	}

	_, changed = n.Watch()
	f.notify()
	f.recheck <- time.Now()
	f.notify()
	f.recheck <- time.Now()
	select {
	case <-changed:
		t.Fatal("an unchanged State notified")
	default:
	}
	wantLog(t, log, "Tailnet: https://"+address+" for "+login)
}

func start(t *testing.T, f *fake) (*tailnet.Tailnet, *lockedBuffer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := &lockedBuffer{}
	n := tailnet.Start(ctx, tailnet.Config{
		Client: f, Port: port, Log: log, Recheck: f.recheck,
		Backoff: func(int) time.Duration { return time.Millisecond },
	})
	return n, log
}

// waitFor waits until the Tailnet's State is want.
func waitFor(t *testing.T, n *tailnet.Tailnet, want tailnet.State) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		got, changed := n.Watch()
		if got == want {
			return
		}
		select {
		case <-changed:
		case <-deadline:
			t.Fatalf("State %+v, want %+v", got, want)
		}
	}
}

func wantLog(t *testing.T, log *lockedBuffer, lines ...string) {
	t.Helper()
	if got, want := log.String(), strings.Join(lines, "\n")+"\n"; got != want {
		t.Fatalf("log:\n%s\nwant:\n%s", got, want)
	}
}
