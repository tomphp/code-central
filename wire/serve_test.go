package wire_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/tomoram/code-central/cli"
	"github.com/tomoram/code-central/store/storetest"
	"github.com/tomoram/code-central/tailnet/tailnettest"
)

// serveWithTailnet runs serve on addr with f as tailscaled.
func serveWithTailnet(t *testing.T, f *tailnettest.Fake, addr string) (stderr *syncBuffer, failed *result) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	listening := make(chan []string, 1)
	done := make(chan result, 1)
	errOut := &syncBuffer{}
	go func() {
		var out bytes.Buffer
		code := cli.Run(ctx, []string{"serve", "--store", t.TempDir()}, cli.Env{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: errOut,
			Getenv:      func(string) string { return "" },
			UserHomeDir: userHomeDir(nil),
			ServeAddrs:  []string{addr},
			Tailnet:     f,
			OnListening: func(a []string) { listening <- a },
		})
		done <- result{code, out.String(), errOut.String()}
	}()
	select {
	case <-listening:
		t.Cleanup(func() { cancel(); <-done })
		return errOut, nil
	case r := <-done:
		cancel()
		return nil, &r
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("serve neither listened nor exited")
		return nil, nil
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitForOutput(t *testing.T, out *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("serve printed no %q:\n%s", want, out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// serveWith runs serve with the given environment, flags and addresses
// (nil addrs: serve picks them, from the settings) and waits until it
// listens or exits.
func serveWith(t *testing.T, env map[string]string, addrs []string, args ...string) (bound []string, stderr *bytes.Buffer, failed *result) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	listening := make(chan []string, 1)
	done := make(chan result, 1)
	var errOut bytes.Buffer
	go func() {
		var out bytes.Buffer
		code := cli.Run(ctx, append([]string{"serve", "--store", t.TempDir()}, args...), cli.Env{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
			Getenv:      func(k string) string { return env[k] },
			UserHomeDir: userHomeDir(env),
			ServeAddrs:  addrs,
			OnListening: func(a []string) { listening <- a },
		})
		done <- result{code, out.String(), errOut.String()}
	}()
	select {
	case a := <-listening:
		t.Cleanup(func() { cancel(); <-done })
		return a, &errOut, nil
	case r := <-done:
		cancel()
		return nil, nil, &r
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("serve neither listened nor exited")
		return nil, nil, nil
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func writeHomeSettings(t *testing.T, home, text string) {
	t.Helper()
	dir := filepath.Join(home, ".config", "code-central")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheLocalPortSettingMovesTheService(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	port := freePort(t)
	writeHomeSettings(t, home, fmt.Sprintf("port: %d\n", port))
	bound, _, failed := serveWith(t, map[string]string{"HOME": home}, nil)
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	if want := fmt.Sprintf("127.0.0.1:%d", port); bound[0] != want {
		t.Fatalf("bound %v, want %s first", bound, want)
	}
	// CODE_CENTRAL_URL then points the CLI at it.
	r := run(t, map[string]string{"CODE_CENTRAL_URL": fmt.Sprintf("http://localhost:%d", port)}, "", "get-workflow")
	if r.code != 0 {
		t.Fatalf("get-workflow: exit %d: %s", r.code, r.stderr)
	}
}

func TestXDGConfigHomeHoldsTheSettings(t *testing.T) {
	t.Parallel()
	cfg := t.TempDir()
	os.MkdirAll(filepath.Join(cfg, "code-central"), 0o755)
	os.WriteFile(filepath.Join(cfg, "code-central", "settings.yaml"), []byte("colour: red\n"), 0o644)
	_, _, failed := serveWith(t, map[string]string{"XDG_CONFIG_HOME": cfg, "HOME": t.TempDir()}, []string{"127.0.0.1:0"})
	if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, "settings.yaml") || !strings.Contains(failed.stderr, "colour") {
		t.Fatalf("serve accepted an unknown setting: %+v", failed)
	}
}

func TestWithNoHOMETheProfileFolderHoldsTheSettings(t *testing.T) {
	t.Parallel()
	profile := t.TempDir()
	writeHomeSettings(t, profile, "port: 70000\n")
	_, _, failed := serveWith(t, map[string]string{"USERPROFILE": profile}, nil)
	want := filepath.Join(profile, ".config", "code-central", "settings.yaml")
	if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, want) {
		t.Fatalf("serve didn't read %s: %+v", want, failed)
	}
}

func TestABadPortSettingRefusesToStart(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeHomeSettings(t, home, "port: 70000\n")
	_, _, failed := serveWith(t, map[string]string{"HOME": home}, nil)
	if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, "port") {
		t.Fatalf("serve accepted port 70000: %+v", failed)
	}
}

func TestLogAppendsServesOutputAndTheErrorItStopsWith(t *testing.T) {
	t.Parallel()
	log := filepath.Join(t.TempDir(), "code-central.log")
	os.WriteFile(log, []byte("an earlier run\n"), 0o644)
	bound, stderr, failed := serveWith(t, nil, []string{"127.0.0.1:0"}, "--log", log, "--bind", "127.0.0.1:0")
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{"an earlier run\n", "--bind: also listening on", "listening on " + fmt.Sprint(bound)} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("log lacks %q:\n%s", want, b)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr %q; want it all in the log", stderr)
	}

	home := t.TempDir()
	writeHomeSettings(t, home, "port: 70000\n")
	if _, _, failed = serveWith(t, map[string]string{"HOME": home}, nil, "--log", log); failed == nil || failed.code != 1 {
		t.Fatalf("serve accepted port 70000: %+v", failed)
	}
	if b, _ = os.ReadFile(log); !strings.Contains(string(b), "code-central serve: ") || !strings.Contains(string(b), "70000") {
		t.Fatalf("log lacks the error serve stopped with:\n%s", b)
	}
}

func TestBindRefusesEverythingButOneSpecificAddress(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"0.0.0.0", "::", "[::]:7733", "0.0.0.0:0", "example.com", ""} {
		_, _, failed := serveWith(t, nil, []string{"127.0.0.1:0"}, "--bind", bad)
		if failed == nil || failed.code != 1 {
			t.Fatalf("--bind %q: serve started", bad)
		}
	}
}

func TestBindRefusesTailscaleRangesNamingTailscaleServe(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"100.64.0.1", "100.127.255.254:7733", "fd7a:115c:a1e0::1", "[fd7a:115c:a1e0:ab12::7]:7733"} {
		_, _, failed := serveWith(t, nil, []string{"127.0.0.1:0"}, "--bind", bad)
		if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, "tailscale serve --bg <port>") {
			t.Fatalf("--bind %q: %+v", bad, failed)
		}
	}
}

func TestServePrintsTheTailnetLineForAnOnAndAnOffState(t *testing.T) {
	t.Parallel()
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	on := tailnettest.New()
	on.Set(tailnettest.Served("laptop.tail1234.ts.net", "zoe@example.com", "http://"+addr))
	stderr, failed := serveWithTailnet(t, on, addr)
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	waitForOutput(t, stderr, "Tailnet: https://laptop.tail1234.ts.net for zoe@example.com\n")

	off := tailnettest.New()
	off.Stop()
	stderr, failed = serveWithTailnet(t, off, "127.0.0.1:0")
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	waitForOutput(t, stderr, "Tailnet: off (Tailscale is not installed or not running)\n")
}

func TestServeUsageSaysNoNotifyAlsoSilencesPush(t *testing.T) {
	t.Parallel()
	r := run(t, nil, "", "help")
	if !strings.Contains(r.stdout, "no Push Notifications") || !strings.Contains(r.stdout, "tailscale serve") {
		t.Fatalf("help: %s", r.stdout)
	}
}

func TestHelpSandboxesSendsThePhoneToTailscaleServeNeverBind(t *testing.T) {
	t.Parallel()
	r := run(t, nil, "", "help", "sandboxes")
	if !strings.Contains(r.stdout, "tailscale serve") || !strings.Contains(r.stdout, "never --bind") {
		t.Fatalf("help sandboxes: %s", r.stdout)
	}
}

func TestServeUsageWarnsAgainstALANAddress(t *testing.T) {
	t.Parallel()
	r := run(t, nil, "", "help")
	if !strings.Contains(r.stdout, "--bind") || !strings.Contains(r.stdout, "never a LAN or Tailscale address") {
		t.Fatalf("help: %s", r.stdout)
	}
}

// --port is the scratch service's way to a spare loopback port, and it
// wins over CODE_CENTRAL_LISTEN.
func TestServePortListensOnThatLoopbackPort(t *testing.T) {
	t.Parallel()
	port := freePort(t)
	env := map[string]string{"CODE_CENTRAL_LISTEN": "127.0.0.1:1"}
	bound, _, failed := serveWith(t, env, nil, "--port", fmt.Sprint(port))
	if failed != nil {
		t.Fatalf("serve failed: exit %d, stderr %q", failed.code, failed.stderr)
	}
	want := fmt.Sprintf("127.0.0.1:%d", port)
	if len(bound) == 0 || bound[0] != want {
		t.Fatalf("bound %v, want %s first", bound, want)
	}
	for _, a := range bound {
		if !strings.HasPrefix(a, "127.0.0.1:") && !strings.HasPrefix(a, "[::1]:") {
			t.Fatalf("bound a non-loopback address %s", a)
		}
	}
}

// serveAt runs serve with exactly args: no --store, so the store comes
// from CODE_CENTRAL_STORE, the settings or the data folder.
func serveAt(t *testing.T, env map[string]string, args ...string) (bound []string, failed *result) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	listening := make(chan []string, 1)
	done := make(chan result, 1)
	go func() {
		var out, errOut bytes.Buffer
		code := cli.Run(ctx, append([]string{"serve"}, args...), cli.Env{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut,
			Getenv:      func(k string) string { return env[k] },
			UserHomeDir: userHomeDir(env),
			ServeAddrs:  []string{"127.0.0.1:0"},
			OnListening: func(a []string) { listening <- a },
		})
		done <- result{code, out.String(), errOut.String()}
	}()
	select {
	case a := <-listening:
		t.Cleanup(func() { cancel(); <-done })
		return a, nil
	case r := <-done:
		cancel()
		return nil, &r
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("serve neither listened nor exited")
		return nil, nil
	}
}

func TestTheStoreSettingOpensASQLiteStore(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	db := filepath.Join(t.TempDir(), "data", "code-central.db")
	writeHomeSettings(t, home, "store:\n  kind: sqlite\n  path: "+db+"\n")
	bound, failed := serveAt(t, map[string]string{"HOME": home})
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	if _, err := os.Stat(db); err != nil {
		t.Fatalf("the database wasn't made: %v", err)
	}
	r := run(t, map[string]string{"CODE_CENTRAL_URL": "http://" + bound[0]}, "", "get-workflow")
	if r.code != 0 {
		t.Fatalf("a call to the service failed: %+v", r)
	}
}

func TestTheStoreFlagOverridesTheStoreSetting(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	db := filepath.Join(t.TempDir(), "code-central.db")
	dir := t.TempDir()
	writeHomeSettings(t, home, "store:\n  kind: sqlite\n  path: "+db+"\n")
	if _, failed := serveAt(t, map[string]string{"HOME": home}, "--store", dir); failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	if _, err := os.Stat(filepath.Join(dir, "store.yaml")); err != nil {
		t.Fatalf("the File Store wasn't made at --store: %v", err)
	}
	if _, err := os.Stat(db); err == nil {
		t.Fatal("the database was made as well")
	}
}

func TestWithNoStoreSettingTheStoreIsFilesInTheDataFolder(t *testing.T) {
	t.Parallel()
	home, data := t.TempDir(), t.TempDir()
	writeHomeSettings(t, home, "notifications: off\n")
	if _, failed := serveAt(t, map[string]string{"HOME": home, "XDG_DATA_HOME": data}); failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	if _, err := os.Stat(filepath.Join(data, "code-central", "store.yaml")); err != nil {
		t.Fatalf("the File Store wasn't made in the data folder: %v", err)
	}
}

// A postgres store reads its URL, credential and all, from the
// environment variable url_env names, or CODE_CENTRAL_DATABASE_URL; the
// settings never hold it.
func TestTheStoreSettingOpensAPostgresStore(t *testing.T) {
	t.Parallel()
	url := storetest.FreshPostgres(t)
	home := t.TempDir()
	writeHomeSettings(t, home, "store:\n  kind: postgres\n  url_env: CC_TEST_DB\n")
	bound, failed := serveAt(t, map[string]string{"HOME": home, "CC_TEST_DB": url})
	if failed != nil {
		t.Fatalf("serve: %+v", *failed)
	}
	r := run(t, map[string]string{"CODE_CENTRAL_URL": "http://" + bound[0]}, "", "get-workflow")
	if r.code != 0 {
		t.Fatalf("a call to the service failed: %+v", r)
	}
	// The service made its tables in that schema.
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var format string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'format'`).Scan(&format); err != nil {
		t.Fatalf("the service didn't make its tables in the schema: %v", err)
	}
}

func TestAPostgresStoreWithoutItsURLRefusesToStartNamingTheVariable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, text, variable string }{
		{"the default variable", "store:\n  kind: postgres\n", "CODE_CENTRAL_DATABASE_URL"},
		{"the variable url_env names", "store:\n  kind: postgres\n  url_env: MY_DB\n", "MY_DB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			writeHomeSettings(t, home, c.text)
			_, failed := serveAt(t, map[string]string{"HOME": home})
			if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, c.variable) {
				t.Fatalf("serve didn't refuse naming %s: %+v", c.variable, failed)
			}
		})
	}
}

func TestAPostgresStoreWithABadURLRefusesToStartWithoutShowingThePassword(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeHomeSettings(t, home, "store:\n  kind: postgres\n")
	_, failed := serveAt(t, map[string]string{"HOME": home, "CODE_CENTRAL_DATABASE_URL": "postgres://alice:s3cret@db.example.com:notaport/central"})
	if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, "CODE_CENTRAL_DATABASE_URL") {
		t.Fatalf("serve didn't refuse naming the variable: %+v", failed)
	}
	if strings.Contains(failed.stderr, "s3cret") {
		t.Fatalf("the password shows: %s", failed.stderr)
	}
}

func TestABadStoreSettingRefusesToStartNamingTheField(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, text, field string }{
		{"an unknown kind", "store:\n  kind: mysql\n", "store.kind"},
		{"no kind", "store:\n  path: /tmp/x\n", "store.kind"},
		{"url_env on a sqlite store", "store:\n  kind: sqlite\n  url_env: DB\n", "store.url_env"},
		{"path on a postgres store", "store:\n  kind: postgres\n  path: /tmp/x\n", "store.path"},
		{"an unknown key", "store:\n  kind: files\n  colour: red\n", "colour"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			writeHomeSettings(t, home, c.text)
			_, failed := serveAt(t, map[string]string{"HOME": home})
			if failed == nil || failed.code != 1 || !strings.Contains(failed.stderr, c.field) || !strings.Contains(failed.stderr, "settings.yaml") {
				t.Fatalf("serve didn't refuse naming %s: %+v", c.field, failed)
			}
		})
	}
}
