package wire

import (
	"context"
	"fmt"
	"github.com/tomoram/code-central/cli"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/tomoram/code-central/app"
	"github.com/tomoram/code-central/home"
	"github.com/tomoram/code-central/store"
)

// DefaultAddrs are the loopback addresses serve binds: .mcp.json says
// localhost, which may resolve to either. Never 0.0.0.0.
var DefaultAddrs = loopback(app.Port)

func loopback(port int) []string {
	p := strconv.Itoa(port)
	return []string{net.JoinHostPort("127.0.0.1", p), net.JoinHostPort("::1", p)}
}

func init() {
	cli.Register("serve", cli.Command{
		Usage: "serve [--store <dir>] [--port <n>] [--bind <ip>] [--no-notify] [--log <file>]  run the service in the foreground; --port serves on that loopback port instead of 7733; --bind adds one address " +
			"(such as the Docker bridge IP), never a LAN or Tailscale address (for the phone, use `tailscale serve --bg <port>`); " +
			"--no-notify sends no OS Notifications and also no Push Notifications; --log appends serve's output to a file",
		Run: runServe,
	})
}

// serveOptions are serve's flags. Add new serve flags here and in
// parseServe.
type serveOptions struct {
	store string
	// port is --port: the loopback port to serve on, 0 for the setting's.
	port int
	// bind is --bind: one extra address, "" for none.
	bind    string
	bindSet bool
	// noNotify is --no-notify: no OS Notifications this run.
	noNotify bool
	// log is --log: the file serve appends its output to, "" for none.
	// Windows' scheduled task needs it, as its action can't redirect.
	log string
}

func parseServe(args []string) (serveOptions, error) {
	fs := cli.FlagSet("serve")
	var o serveOptions
	fs.StringVar(&o.store, "store", "", "store directory")
	fs.IntVar(&o.port, "port", 0, "loopback port to serve on")
	fs.StringVar(&o.bind, "bind", "", "one extra address to listen on")
	fs.BoolVar(&o.noNotify, "no-notify", false, "send no OS Notifications this run")
	fs.StringVar(&o.log, "log", "", "file to append output to")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return o, err
	}
	if len(pos) > 0 {
		return o, cli.UsageError("unexpected argument %q", pos[0])
	}
	if o.port != 0 && (o.port < 1 || o.port > 65535) {
		return o, cli.UsageError("--port %d is not a port", o.port)
	}
	o.bindSet = cli.IsSet(fs, "bind")
	return o, nil
}

// runServe is the serve command: it reads the flags and the local
// settings, then runs the service (app.Run) until ctx ends. Startup
// failures exit 1 with a message on stderr.
func runServe(ctx context.Context, e cli.Env, args []string) (err error) {
	o, err := parseServe(args)
	if err != nil {
		return err
	}
	if o.log != "" {
		f, ferr := os.OpenFile(o.log, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
		if ferr != nil {
			return ferr
		}
		defer f.Close()
		// A crash's stack goes there too, and so does the error serve
		// stops with, which Run prints only to the original stderr.
		debug.SetCrashOutput(f, debug.CrashOptions{})
		defer debug.SetCrashOutput(nil, debug.CrashOptions{})
		defer func() {
			if err != nil {
				fmt.Fprintf(f, "code-central serve: %v\n", err)
			}
		}()
		e.Stdout, e.Stderr = f, f
	}
	local, err := loadSettings(e.Home())
	if err != nil {
		return err
	}
	var bind string
	if o.bindSet {
		if bind, err = parseBind(o.bind, local.Port); err != nil {
			return err
		}
	}
	loc, err := storeLocation(o.store, local, e.Home())
	if err != nil {
		return err
	}
	addrs := e.ServeAddrs
	if addrs == nil && o.port != 0 {
		addrs = loopback(o.port)
	}
	if l := e.Getenv("CODE_CENTRAL_LISTEN"); addrs == nil && l != "" {
		// For the end-to-end tier, which must never bind the real port.
		addrs = strings.Split(l, ",")
	}
	if addrs == nil {
		addrs = loopback(local.Port)
	}
	notifier := e.Notifier
	if local.Notifications != "on" || o.noNotify {
		notifier = nil
	}
	return app.Run(ctx, app.Options{
		Store: loc, Addrs: addrs, Bind: bind, Version: e.StampedVersion(),
		Stdout: e.Stdout, Stderr: e.Stderr, Notifier: notifier, Tailnet: e.Tailnet, OnListening: e.OnListening,
	})
}

// storeIsAFolder is whether the Store is the File Store store.Dir names,
// from the --store flag, CODE_CENTRAL_STORE or the data folder, rather
// than the settings' store: block.
func storeIsAFolder(flag string, local settings, h home.Lookup) bool {
	return flag != "" || h.Getenv("CODE_CENTRAL_STORE") != "" || local.Store == nil
}

// storeLocation resolves the Store serve opens: the --store flag or
// CODE_CENTRAL_STORE name a File Store at their folder, else the
// settings' store: block names the Kind and place (blockLocation), else
// it is a File Store in the data folder.
func storeLocation(flag string, local settings, h home.Lookup) (store.Location, error) {
	if storeIsAFolder(flag, local, h) {
		dir, err := store.Dir(flag, h)
		return store.Location{Kind: store.Files, Path: dir}, err
	}
	return blockLocation(*local.Store, h)
}

// blockLocation resolves the Store a store: block names: a postgres
// store's URL, with its credential, comes from the environment variable
// url_env names, and the Location keeps it unseen; a files or sqlite
// store without a path is in the data folder.
func blockLocation(b storeSettings, h home.Lookup) (store.Location, error) {
	if store.Kind(b.Kind) == store.Postgres {
		name := b.URLEnv
		if name == "" {
			name = defaultURLEnv
		}
		url := h.Getenv(name)
		if url == "" {
			return store.Location{}, fmt.Errorf("the postgres store needs its URL in %s, which is not set", name)
		}
		l, err := store.PostgresLocation(url)
		if err != nil {
			return l, fmt.Errorf("%s: %w", name, err)
		}
		return l, nil
	}
	l := store.Location{Kind: store.Kind(b.Kind), Path: b.Path}
	if l.Path == "" {
		dir, err := store.Dir("", h)
		if err != nil {
			return l, err
		}
		l.Path = dir
		if l.Kind == store.SQLite {
			l.Path = filepath.Join(dir, "code-central.db")
		}
	}
	return l, nil
}

var tailscaleRanges = []*net.IPNet{
	{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)},
	{IP: net.ParseIP("fd7a:115c:a1e0::"), Mask: net.CIDRMask(48, 128)},
}

func tailscaleRange(ip net.IP) bool {
	for _, r := range tailscaleRanges {
		if r.Contains(ip) {
			return true
		}
	}
	return false
}

// parseBind checks --bind: one specific IP address, with an optional port
// (default: the service's port). It is never 0.0.0.0 or ::.
func parseBind(v string, port int) (addr string, err error) {
	host, p := v, strconv.Itoa(port)
	if h, pp, err := net.SplitHostPort(v); err == nil {
		host, p = h, pp
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return "", cli.UsageError("--bind takes one IP address, such as the Docker bridge IP, not %q", v)
	}
	if tailscaleRange(ip) {
		return "", cli.UsageError("--bind never takes a Tailscale address (%s): for the phone, run `tailscale serve --bg <port>` and let Code Central follow it", host)
	}
	if ip.IsUnspecified() {
		return "", cli.UsageError("--bind never takes %s: it would expose the service to the network; name one specific address", host)
	}
	return net.JoinHostPort(host, p), nil
}
