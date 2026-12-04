// Package tailscaled is the tailnet module's adapter over Tailscale's Go
// client: the only code that imports tailscale.com. It has no unit test;
// the manual checklist covers it against a real tailscaled.
package tailscaled

import (
	"context"
	"strings"

	"tailscale.com/client/local"
	"tailscale.com/ipn"

	"github.com/tomoram/code-central/tailnet"
)

// Client reaches the local tailscaled over its LocalAPI.
type Client struct {
	lc local.Client
}

func (c *Client) Status(ctx context.Context) (tailnet.Status, error) {
	st, err := c.lc.Status(ctx)
	if err != nil {
		return tailnet.Status{}, err
	}
	if st.Self == nil {
		return tailnet.Status{BackendState: st.BackendState}, nil
	}
	s := tailnet.Status{BackendState: st.BackendState, DNSName: st.Self.DNSName}
	if st.Self.Tags != nil {
		s.Tags = st.Self.Tags.AsSlice()
	}
	if owner, ok := st.User[st.Self.UserID]; ok && len(s.Tags) == 0 {
		s.OwnerLogin = owner.LoginName
	}
	return s, nil
}

// ServeConfig flattens the background config and every foreground one.
func (c *Client) ServeConfig(ctx context.Context) (tailnet.ServeConfig, error) {
	sc, err := c.lc.GetServeConfig(ctx)
	out := tailnet.ServeConfig{HTTPS: map[uint16]bool{}, Web: map[string]map[string]string{}}
	if err != nil || sc == nil {
		return out, err
	}
	add := func(sc *ipn.ServeConfig) {
		for port, h := range sc.TCP {
			if h != nil && h.HTTPS {
				out.HTTPS[port] = true
			}
		}
		for hp, web := range sc.Web {
			if web == nil {
				continue
			}
			mounts := map[string]string{}
			for mount, h := range web.Handlers {
				if h != nil {
					mounts[mount] = h.Proxy
				}
			}
			out.Web[strings.ToLower(string(hp))] = mounts
		}
	}
	add(sc)
	for _, fg := range sc.Foreground {
		if fg != nil {
			add(fg)
		}
	}
	return out, nil
}

func (c *Client) WatchBus(ctx context.Context) (tailnet.Bus, error) {
	w, err := c.lc.WatchIPNBus(ctx, 0)
	if err != nil {
		return nil, err
	}
	return bus{w}, nil
}

type bus struct{ w *local.IPNBusWatcher }

func (b bus) Next() error {
	_, err := b.w.Next()
	return err
}

func (b bus) Close() error { return b.w.Close() }
