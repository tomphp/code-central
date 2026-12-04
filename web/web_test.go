package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestTheManifestIsServedAsAWebAppManifest(t *testing.T) {
	ui := handler(fstest.MapFS{"manifest.webmanifest": {Data: []byte(`{"name":"Code Central"}`)}})

	rec := httptest.NewRecorder()
	ui.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))

	if got := rec.Header().Get("Content-Type"); got != "application/manifest+json" {
		t.Fatalf("Content-Type = %q, want application/manifest+json", got)
	}
}
