// The Tailnet State, and how it follows from what tailscaled reports.

package tailnet

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// State is the Tailnet State: on, with the Tailnet Address the phone
// opens and the Tailnet Login the Guard admits there; or off, with the
// Reason. The zero State is off before the first look at tailscaled.
type State struct {
	On      bool
	Address string
	Login   string
	Reason  Reason
}

// Reason says why the Tailnet State is off, as serve prints it.
type Reason string

// The Reasons, in the order the module checks for them.
const (
	// NotRunning is tailscaled unreachable, stopped or still starting.
	NotRunning Reason = "Tailscale is not installed or not running"
	// LoggedOut is a node awaiting a login or the machine's approval.
	LoggedOut Reason = "logged out of Tailscale"
	// Tagged is a node with ACL tags, which has no owner to admit.
	Tagged Reason = "this machine is a tagged node"
	// NoServe is no HTTPS handler at "/" on the Tailnet Address proxying
	// to the service's loopback port.
	NoServe Reason = "no Serve config proxies HTTPS to this port"
)

// String is the line serve prints and the log gets on each change.
func (s State) String() string {
	if s.On {
		return "Tailnet: https://" + s.Address + " for " + s.Login
	}
	return "Tailnet: off (" + string(s.Reason) + ")"
}

// stateOf asks c for this machine's Tailnet State, served on port.
func stateOf(ctx context.Context, c Client, port int) State {
	st, err := c.Status(ctx)
	if err != nil {
		return State{Reason: NotRunning}
	}
	switch st.BackendState {
	case "Running":
	case "NeedsLogin", "NeedsMachineAuth":
		return State{Reason: LoggedOut}
	default:
		return State{Reason: NotRunning}
	}
	if len(st.Tags) > 0 || st.OwnerLogin == "" {
		return State{Reason: Tagged}
	}
	address := strings.TrimSuffix(st.DNSName, ".")
	sc, err := c.ServeConfig(ctx)
	if err != nil || address == "" || !sc.servesHTTPS(address, port) {
		return State{Reason: NoServe}
	}
	return State{On: true, Address: address, Login: st.OwnerLogin}
}

// servesHTTPS is whether https://<address>/ proxies to port on loopback.
func (sc ServeConfig) servesHTTPS(address string, port int) bool {
	if !sc.HTTPS[443] {
		return false
	}
	for hostPort, mounts := range sc.Web {
		host, p, err := net.SplitHostPort(hostPort)
		if err == nil && p == "443" && strings.EqualFold(host, address) && proxiesTo(mounts["/"], port) {
			return true
		}
	}
	return false
}

// proxiesTo is whether a Serve proxy target, in any form tailscale serve
// takes ("7733", "localhost:7733", "http://127.0.0.1:7733/"), is port on
// loopback.
func proxiesTo(target string, port int) bool {
	if target == "" {
		return false
	}
	if n, err := strconv.Atoi(target); err == nil {
		return n == port
	}
	if !strings.Contains(target, "://") {
		target = "http://" + target
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "http" {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return u.Port() == strconv.Itoa(port)
	}
	return false
}
