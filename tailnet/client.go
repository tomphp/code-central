// What the module asks of tailscaled, in its own terms.

package tailnet

import "context"

// Client is what the module needs of tailscaled. The adapter over
// Tailscale's own client is package tailscaled; tests use a fake.
type Client interface {
	Status(ctx context.Context) (Status, error)
	ServeConfig(ctx context.Context) (ServeConfig, error)
	// WatchBus follows the IPN bus until ctx ends or the Bus is closed.
	WatchBus(ctx context.Context) (Bus, error)
}

// Bus is a live subscription to tailscaled's IPN bus.
type Bus interface {
	// Next waits for the next notification; an error means the bus has
	// dropped.
	Next() error
	Close() error
}

// Status is this machine's node as tailscaled reports it.
type Status struct {
	// BackendState is tailscaled's state: Running, NeedsLogin,
	// NeedsMachineAuth, Stopped, Starting or NoState.
	BackendState string
	// DNSName is the node's full name, ending in a dot.
	DNSName string
	// Tags are the node's ACL tags; a tagged node has no owner.
	Tags []string
	// OwnerLogin is the login of the node's owner, "" for none.
	OwnerLogin string
}

// ServeConfig is the part of tailscaled's Serve config that says what
// it proxies.
type ServeConfig struct {
	// HTTPS holds the ports tailscaled terminates HTTPS on.
	HTTPS map[uint16]bool
	// Web maps each "<host>:<port>" to its handlers' proxy targets by
	// mount point.
	Web map[string]map[string]string
}
