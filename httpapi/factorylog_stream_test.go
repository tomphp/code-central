package httpapi_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/httpapi"
	"github.com/tomoram/code-central/ids"
	"github.com/tomoram/code-central/managedfactory"
	"github.com/tomoram/code-central/ops"
	"github.com/tomoram/code-central/ops/bind"
	"github.com/tomoram/code-central/store"
)

// factoryLogService serves a registered service svc over st, returning its
// Core and its address.
func factoryLogService(t *testing.T, st store.Store, clk clock.Clock, svc core.Service) (*core.Core, string) {
	t.Helper()
	c := core.New(st, clk, &ids.Sequence{})
	c.SetService(svc)
	if err := c.Register(context.Background()); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	httpapi.Register(mux, bind.Serve(c))
	return c, liveServer(t, mux).URL
}

func createAcme(t *testing.T, c *core.Core) {
	t.Helper()
	if _, err := c.CreateProject(context.Background(), api.CreateProjectInput{Key: "acme"}); err != nil {
		t.Fatal(err)
	}
}

func factoryLogStream(t *testing.T, url, lastID string) *bufio.Reader {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	header := http.Header{}
	if lastID != "" {
		header.Set("Last-Event-ID", lastID)
	}
	return openSSE(t, ctx, url+"/api/p/acme/factory-log/stream", header)
}

func wantLines(t *testing.T, r *bufio.Reader, want ...string) {
	t.Helper()
	var got []string
	for range want {
		name, data := nextEvent(t, r)
		if name != "line" {
			t.Fatalf("got a %s event %s, want a line", name, data)
		}
		got = append(got, data)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func newLogService(t *testing.T) (*core.Core, string) {
	t.Helper()
	clk := clock.NewFake(time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC))
	c, url := factoryLogService(t, store.NewMemory(), clk, core.Service{ID: "a", Host: "laptop"})
	createAcme(t, c)
	return c, url
}

func TestAFactoryLogStreamSendsTheBufferedLinesThenEachNewOne(t *testing.T) {
	c, url := newLogService(t)
	c.FactoryLog().Append("acme", "one")
	c.FactoryLog().Append("acme", "two")
	c.FactoryLog().Append("beta", "not acme's")

	r := factoryLogStream(t, url, "")
	wantLines(t, r, `{"seq":1,"line":"one"}`, `{"seq":2,"line":"two"}`)
	c.FactoryLog().Append("acme", "three")
	wantLines(t, r, `{"seq":3,"line":"three"}`)
}

func TestAFactoryLogStreamSendsOnlyTheLastThousandLines(t *testing.T) {
	c, url := newLogService(t)
	for i := range managedfactory.LogLines + 2 {
		c.FactoryLog().Append("acme", fmt.Sprint("line ", i))
	}
	wantLines(t, factoryLogStream(t, url, ""), `{"seq":3,"line":"line 2"}`)
}

func TestAFactoryLogStreamWithLastEventIDResumesAfterIt(t *testing.T) {
	c, url := newLogService(t)
	for _, l := range []string{"one", "two", "three"} {
		c.FactoryLog().Append("acme", l)
	}
	wantLines(t, factoryLogStream(t, url, "2"), `{"seq":3,"line":"three"}`)
}

func TestAFactoryLogStreamOfAnUnknownProjectIsNotFound(t *testing.T) {
	_, url := newLogService(t)
	res, err := http.Get(url + "/api/p/nope/factory-log/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d, want 404", res.StatusCode)
	}
}

func TestAFactoryLogStreamOfALogAnotherServiceHoldsNamesItsHostAndEnds(t *testing.T) {
	st := store.NewMemory()
	clk := clock.NewFake(time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC))
	laptop, _ := factoryLogService(t, st, clk, core.Service{ID: "a", Host: "laptop"})
	desktop, url := factoryLogService(t, st, clk, core.Service{ID: "b", Host: "desktop"})
	createAcme(t, laptop)
	laptop.ReportManagedFactoryRun(context.Background(), "acme", api.ManagedFactoryRunReport{})
	desktop.RefreshManagedFactoryRuns(context.Background())
	desktop.FactoryLog().Append("acme", "not the laptop's")

	r := factoryLogStream(t, url, "")
	if name, data := nextEvent(t, r); name != "host" || data != `{"host":"laptop"}` {
		t.Fatalf("got %s %s, want the laptop named", name, data)
	}
	if line, err := r.ReadString('\n'); err != io.EOF {
		t.Fatalf("read %q, %v, want the stream ended", line, err)
	}
}

func TestTheFactoryLogStreamIsNoOperationSoNoMCPToolOrCLICommandServesIt(t *testing.T) {
	path := strings.TrimPrefix(httpapi.FactoryLogStreamPath, "GET ")
	for _, op := range ops.Definitions() {
		if _, route := op.Route(); route == path {
			t.Fatalf("%s serves the Factory Log stream's route", op.Op().Name)
		}
	}
}
