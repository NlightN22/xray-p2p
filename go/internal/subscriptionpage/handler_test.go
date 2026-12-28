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
	"github.com/NlightN22/xray-p2p/go/internal/identity"
)

const goodToken = "good-token-0123456789-abcdefghij"

func testAccess() *controlplane.SubscriptionAccess {
	sum := sha256.Sum256([]byte(goodToken))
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
		got := request(testAccess(), http.MethodGet, "/s/"+goodToken, map[string]string{"User-Agent": agent})
		data, err := base64.StdEncoding.DecodeString(got.Body.String())
		if got.Code != http.StatusOK || err != nil || string(data) != want {
			t.Errorf("%q: status %d, body %q, err %v", agent, got.Code, data, err)
		}
	}
}

func TestHandlerServesPageToBrowsers(t *testing.T) {
	browser := map[string]string{"User-Agent": "Mozilla/5.0", "Accept": "text/html", "Accept-Language": "ru-RU,ru;q=0.9"}
	got := request(testAccess(), http.MethodGet, "/s/"+goodToken, browser)
	body := got.Body.String()
	for _, want := range []string{"anna", "Подключение", "Подписка", "vless://full", "https://vpn.example.com:31944/s/" + goodToken, "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("page misses %q", want)
		}
	}
	if strings.Index(body, "Подключение") > strings.Index(body, "Подписка") {
		t.Error("connection must precede the subscription")
	}
	browser["Accept-Language"] = "de"
	if body := request(testAccess(), http.MethodGet, "/s/"+goodToken, browser).Body.String(); !strings.Contains(body, "Subscription") {
		t.Error("English is the fallback language")
	}
}

func TestHandlerHidesEverythingElse(t *testing.T) {
	disabled := testAccess()
	disabled.Users = nil
	for name, got := range map[string]*httptest.ResponseRecorder{
		"unknown token":    request(testAccess(), http.MethodGet, "/s/"+strings.Repeat("a", 32), nil),
		"no token":         request(testAccess(), http.MethodGet, "/s/", nil),
		"root":             request(testAccess(), http.MethodGet, "/", nil),
		"extra segment":    request(testAccess(), http.MethodGet, "/s/"+goodToken+"/x", nil),
		"post":             request(testAccess(), http.MethodPost, "/s/"+goodToken, nil),
		"inactive user":    request(disabled, http.MethodGet, "/s/"+goodToken, nil),
		"feature disabled": request(nil, http.MethodGet, "/s/"+goodToken, nil),
	} {
		if got.Code != http.StatusNotFound || got.Body.String() != "404 page not found\n" {
			t.Errorf("%s: %d %q", name, got.Code, got.Body.String())
		}
	}
}

func TestHandlerRefusesMalformedTokensWithoutReadingTheRuntime(t *testing.T) {
	loads := 0
	handler := NewHandler(func() (*controlplane.SubscriptionAccess, error) {
		loads++
		return testAccess(), nil
	})
	for _, token := range []string{
		"short", goodToken + "a", goodToken[:31], goodToken[:31] + ".", goodToken[:31] + "%20", goodToken[:30] + "%C3%A9",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, PathPrefix+token, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%q: status %d", token, recorder.Code)
		}
	}
	if loads != 0 {
		t.Fatalf("runtime read %d times", loads)
	}
	issued, err := identity.NewSubscriptionToken()
	if err != nil || !validToken(issued) {
		t.Fatalf("issued tokens must be accepted: %v", err)
	}
}

func TestHandlerTitlesTheProfileWithoutTheToken(t *testing.T) {
	got := request(testAccess(), http.MethodGet, "/s/"+goodToken, map[string]string{"User-Agent": "HiddifyNext/2.0"})
	value, ok := strings.CutPrefix(got.Header().Get("profile-title"), "base64:")
	title, err := base64.StdEncoding.DecodeString(value)
	if !ok || err != nil || string(title) != "anna@vpn.example.com" {
		t.Fatalf("title %q, %v", title, err)
	}
	for key, values := range got.Header() {
		if strings.Contains(strings.Join(values, " "), goodToken) {
			t.Fatalf("header %s carries the token", key)
		}
	}
}

func TestHandlerNamesProfilesForApplicationsOnly(t *testing.T) {
	access := testAccess()
	access.Users[0].AppLink = "vless://full#Anna"
	got := request(access, http.MethodGet, "/s/"+goodToken, map[string]string{"User-Agent": "v2rayN/7.0"})
	if data, err := base64.StdEncoding.DecodeString(got.Body.String()); err != nil || string(data) != "vless://full#Anna\n" {
		t.Errorf("application body %q, err %v", data, err)
	}
	browser := map[string]string{"User-Agent": "Mozilla/5.0", "Accept": "text/html"}
	if page := request(access, http.MethodGet, "/s/"+goodToken, browser).Body.String(); strings.Contains(page, "vless://full#Anna") {
		t.Error("the page must offer the link that keeps the user label")
	}
}
