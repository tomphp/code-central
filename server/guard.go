package server

import (
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/tomoram/code-central/tailnet"
)

// LocalHosts are the host names the service answers to: loopback and the
// name a Docker container uses to reach its host.
var LocalHosts = []string{"localhost", "127.0.0.1", "::1", "host.docker.internal"}

// Guard is the HTTP middleware in front of MCP, the HTTP API and the UI.
// It stops DNS rebinding, cross-site browser requests and anyone but the
// owner on the tailnet. Its rules, in order:
//   - a request through Tailscale Funnel is refused;
//   - a Host in LocalHosts or an extra (--bind) address is admitted,
//     unless the request came through tailscale serve;
//   - the Tailnet Address is admitted while the Tailnet State is on, only
//     for the Tailnet Login, as tailscale serve names it;
//   - anything else is refused.
//
// A missing Origin is allowed (non-browser clients send none), but a
// present one must name the admitted host: any local one for a local
// Host, https://<Tailnet Address> for the Tailnet Address.
//
// A refusal is a 403 naming its rule. Guard never sends CORS headers, so
// a browser on another origin cannot read a response either. The Actor
// is not its concern: Calls sets it on each operation. tailnetState gives
// the current Tailnet State; nil keeps the tailnet off.
func Guard(next http.Handler, tailnetState func() tailnet.State, extraHosts ...string) http.Handler {
	if tailnetState == nil {
		tailnetState = func() tailnet.State { return tailnet.State{} }
	}
	local := map[string]bool{}
	for _, h := range append(append([]string{}, LocalHosts...), extraHosts...) {
		local[strings.ToLower(strings.Trim(h, "[]"))] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refusal := refuse(r, local, tailnetState()); refusal != "" {
			http.Error(w, "forbidden: "+refusal, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// refuse is why the Guard refuses r, "" to admit it.
func refuse(r *http.Request, local map[string]bool, tn tailnet.State) string {
	if _, funnel := r.Header["Tailscale-Funnel-Request"]; funnel {
		return "requests through Tailscale Funnel are not accepted"
	}
	host, ok := hostname(r.Host)
	switch {
	case ok && local[host] && throughServe(r):
		return "a request through tailscale serve must name the Tailnet Address"
	case ok && local[host]:
		return refuseOrigin(r, func(u *url.URL) bool { return local[strings.ToLower(u.Hostname())] })
	case ok && tn.On && host == strings.ToLower(tn.Address):
		if login, err := new(mime.WordDecoder).DecodeHeader(r.Header.Get("Tailscale-User-Login")); err != nil || login != tn.Login {
			return "only the Tailnet Login is admitted on the Tailnet Address"
		}
		return refuseOrigin(r, func(u *url.URL) bool { return u.Scheme == "https" && strings.EqualFold(u.Host, tn.Address) })
	}
	const refusal = "Host must be localhost, 127.0.0.1, [::1], host.docker.internal or the Tailnet Address"
	if tn.Reason != "" {
		return refusal + "; " + tn.String()
	}
	return refusal
}

// refuseOrigin refuses a present Origin that isn't admitted.
func refuseOrigin(r *http.Request, admitted func(*url.URL) bool) string {
	origins, present := r.Header["Origin"]
	if !present {
		return ""
	}
	u, err := url.Parse(strings.Join(origins, ""))
	if err != nil || u.Host == "" || !admitted(u) {
		return "cross-origin requests are not accepted"
	}
	return ""
}

// tailscaleRanges are the addresses Tailscale gives its nodes.
var tailscaleRanges = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

// throughServe is whether r came through tailscale serve, which keeps the
// client's Host: it names a Tailscale login, or forwards for a Tailscale
// address (a tagged device gets no login).
func throughServe(r *http.Request) bool {
	if _, ok := r.Header["Tailscale-User-Login"]; ok {
		return true
	}
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for _, a := range strings.Split(v, ",") {
			if ip, err := netip.ParseAddr(strings.TrimSpace(a)); err == nil && IsTailscale(ip) {
				return true
			}
		}
	}
	return false
}

// IsTailscale is whether ip is an address Tailscale gives its nodes.
func IsTailscale(ip netip.Addr) bool {
	for _, p := range tailscaleRanges {
		if p.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}

// hostname strips an optional port and IPv6 brackets from a Host header.
// A bare IPv6 address without brackets is not a valid Host.
func hostname(hostport string) (string, bool) {
	if hostport == "" {
		return "", false
	}
	h := hostport
	if strings.Contains(hostport, "]") || strings.Count(hostport, ":") == 1 {
		if hh, _, err := net.SplitHostPort(hostport); err == nil {
			h = hh
		} else if strings.HasPrefix(hostport, "[") && strings.HasSuffix(hostport, "]") {
			h = hostport[1 : len(hostport)-1]
		} else {
			return "", false
		}
	} else if strings.Contains(hostport, ":") {
		return "", false
	}
	return strings.ToLower(h), true
}
