package subscriptionpage

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func testAccess() *controlplane.SubscriptionAccess {
	sum := sha256.Sum256([]byte("good-token"))
	return &controlplane.SubscriptionAccess{Host: "vpn.example.com", Port: 31944, Users: []controlplane.SubscriptionUser{{
		TokenSHA256: hex.EncodeToString(sum[:]), UserLabel: "anna",
		Link: "vless://full", PlainLink: "vless://plain",
	}}}
}

func request(access *controlplane.SubscriptionAccess, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	handler := NewHandler(func() (*controlplane.SubscriptionAccess, error) { return access, nil })
	req := httptest.NewRequest(method, path, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func TestHandlerServesLinksToClients(t *testing.T) {
	for agent, want := range map[string]string{
		"v2rayN/7.0":         "vless://full\n",
		"Go-http-client/2.0": "vless://plain\n",
		"":                   "vless://full\n",
	} {
		got := request(testAccess(), http.MethodGet, "/s/good-token", map[string]string{"User-Agent": agent})
		data, err := base64.StdEncoding.DecodeString(got.Body.String())
		if got.Code != http.StatusOK || err != nil || string(data) != want {
			t.Errorf("%q: status %d, body %q, err %v", agent, got.Code, data, err)
		}
	}
}

func TestHandlerServesPageToBrowsers(t *testing.T) {
	browser := map[string]string{"User-Agent": "Mozilla/5.0", "Accept": "text/html", "Accept-Language": "ru-RU,ru;q=0.9"}
	got := request(testAccess(), http.MethodGet, "/s/good-token", browser)
	body := got.Body.String()
	for _, want := range []string{"anna", "Подключение", "Подписка", "vless://full", "https://vpn.example.com:31944/s/good-token", "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("page misses %q", want)
		}
	}
	if strings.Index(body, "Подключение") > strings.Index(body, "Подписка") {
		t.Error("connection must precede the subscription")
	}
	browser["Accept-Language"] = "de"
	if body := request(testAccess(), http.MethodGet, "/s/good-token", browser).Body.String(); !strings.Contains(body, "Subscription") {
		t.Error("English is the fallback language")
	}
}

func TestHandlerHidesEverythingElse(t *testing.T) {
	disabled := testAccess()
	disabled.Users = nil
	for name, got := range map[string]*httptest.ResponseRecorder{
		"unknown token":    request(testAccess(), http.MethodGet, "/s/other", nil),
		"no token":         request(testAccess(), http.MethodGet, "/s/", nil),
		"root":             request(testAccess(), http.MethodGet, "/", nil),
		"extra segment":    request(testAccess(), http.MethodGet, "/s/good-token/x", nil),
		"post":             request(testAccess(), http.MethodPost, "/s/good-token", nil),
		"inactive user":    request(disabled, http.MethodGet, "/s/good-token", nil),
		"feature disabled": request(nil, http.MethodGet, "/s/good-token", nil),
	} {
		if got.Code != http.StatusNotFound || got.Body.String() != "404 page not found\n" {
			t.Errorf("%s: %d %q", name, got.Code, got.Body.String())
		}
	}
}
