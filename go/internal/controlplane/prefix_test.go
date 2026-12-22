package controlplane

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	ownedhttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

func TestPrefixKeepsSignatureValid(t *testing.T) {
	users := []AuthUser{{Label: "alice", Credential: "secret"}}
	verify := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := VerifyRequest(r, nil, users, time.Now(), 0); err != nil {
			w.WriteHeader(http.StatusForbidden)
		}
	})
	server := httptest.NewServer(PrefixHandler(verify, func() []string { return []string{"/new", "/old"} }))
	defer server.Close()
	base := ownedhttp.NewClient(ownedhttp.ClientOptions{Timeout: time.Second})
	defer func() { _ = base.Shutdown(t.Context()) }()

	for prefix, want := range map[string]int{"/new": 200, "/old": 200, "": 404, "/other": 404} {
		req, err := http.NewRequest(http.MethodGet, server.URL+PathSubscription, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := ApplyHeaders(req, "alice", "secret", "nonce", nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		resp, err := WithPrefix(base, prefix).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want || req.URL.Path != PathSubscription {
			t.Fatalf("prefix %q: status %d, path %s", prefix, resp.StatusCode, req.URL.Path)
		}
	}
}

func TestPrefixAppliesToHAPeerRoutes(t *testing.T) {
	var seen string
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.URL.Path })
	const route = "/control/v1/ha/prepare"
	for _, tc := range []struct{ accepted, request, want string }{
		{"", route, route},
		{"/hidden", "/hidden" + route, route},
		{"/hidden", route, ""},
	} {
		seen = ""
		handler := PrefixHandler(next, func() []string { return []string{tc.accepted} })
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, tc.request, nil))
		if seen != tc.want {
			t.Fatalf("prefix %q, request %s: served %q", tc.accepted, tc.request, seen)
		}
	}
}

func TestSubscriptionHidesCommunicationFromOldClients(t *testing.T) {
	now := time.Now().UTC()
	plain, err := BuildSubscription(Subscription{Profile: "trojan-tls", Host: "hub.example", Port: 443, Parameters: map[string]string{"tunnel_port": "443"}}, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	full := plain
	full.Parameters = map[string]string{"tunnel_port": "443", ParameterCommunicationPort: "31000", ParameterCommunicationPath: "/x"}
	full.Generation = ""
	if full, err = BuildSubscription(full, now, time.Hour); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, PathSubscription, nil)
	old, err := subscriptionFor(request, full, now)
	if err != nil || old.Generation != plain.Generation || old.Parameters[ParameterCommunicationPort] != "" {
		t.Fatalf("old client view: %+v, %v", old, err)
	}
	request.Header.Set(HeaderCapabilities, CapabilityCommunication)
	current, err := subscriptionFor(request, full, now)
	if err != nil || current.Generation != full.Generation || full.Parameters[ParameterCommunicationPort] != "31000" {
		t.Fatalf("new client view: %+v, %v", current, err)
	}
}
