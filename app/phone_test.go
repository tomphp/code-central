package app_test

import (
	"encoding/json"
	"net"
	"net/http"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/app"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/httpapi"
	"github.com/tomoram/code-central/tailnet/tailnettest"
)

func TestThePhoneHasVAPIDKeysAndFollowsTheTailnet(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	served := tailnettest.New()
	served.Set(tailnettest.Served(tailnetAddress, tailnetLogin, "http://"+addr))
	if _, err := start(t, app.Options{Addrs: []string{addr}, Tailnet: served}); err != nil {
		t.Fatal(err)
	}
	var v api.PhoneView
	codecentraltest.Eventually(t, func() bool {
		v = getPhone(t, addr)
		return v.Tailnet.On
	}, "the phone never saw the tailnet on: %+v", &v)
	if v.Tailnet.URL != "https://"+tailnetAddress || v.VAPIDPublicKey == "" {
		t.Fatalf("phone = %+v, want the Tailnet Address's URL and a VAPID public key", v)
	}
}

func getPhone(t *testing.T, addr string) api.PhoneView {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(httpapi.ActorHeader, string(api.Human))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var v api.PhoneView
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("get_phone: %d %v", resp.StatusCode, err)
	}
	return v
}
