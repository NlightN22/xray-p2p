package server

import (
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
)

func TestServerXHTTPProfileAndLink(t *testing.T) {
	cfg := config.ServerConfig{Profile: string(tunnel.ProfileVLESSXHTTPTLS), XHTTP: config.ServerXHTTPConfig{Path: "/custom", Host: "front.example", Mode: "stream-one"}}
	ep, err := serverTunnelEndpoint(cfg)
	if err != nil {
		t.Fatal(err)
	}
	xray := xrayconfig.ServerXrayConfig{}
	xray.Inbounds.Trojan.Tag = "public"
	inbound := buildTunnelInbound(xray, ep.Profile, 443, "cert.pem", "key.pem", false, []trojanClient{{Email: "alice", Password: "550e8400-e29b-41d4-a716-446655440000"}})
	if err := configureServerXHTTP([]any{inbound}, cfg, "public"); err != nil {
		t.Fatal(err)
	}
	stream := inbound["streamSettings"].(map[string]any)
	settings := stream["xhttpSettings"].(map[string]any)
	if stream["network"] != "xhttp" || stream["security"] != "tls" || settings["path"] != "/custom" || settings["host"] != "front.example" {
		t.Fatalf("unexpected stream: %#v", stream)
	}
	user := inbound["settings"].(map[string]any)["clients"].([]any)[0].(map[string]any)
	if _, exists := user["flow"]; exists {
		t.Fatalf("XHTTP must not inherit Vision flow: %#v", user)
	}
	link, err := buildXHTTPLink(trojanLinkParams{host: "hub.example", port: 443, xhttp: ep.XHTTP, pinnedPeerSHA256: "pin", verifyPeerCertName: "hub.example"}, user["id"].(string), "alice")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pcs=pin", "vcn=hub.example", "type=xhttp", "security=tls", "alpn=h2", "sni=hub.example", "encryption=none"} {
		if !strings.Contains(link, want) {
			t.Fatalf("link misses %q: %s", want, link)
		}
	}
	if strings.Contains(link, "xp2p_") || strings.Contains(link, "flow=") {
		t.Fatalf("non-standard XHTTP link parameters: %s", link)
	}
	parsed, err := tunnel.ParseLink(link)
	if err != nil || parsed.Endpoint.Profile != ep.Profile || parsed.Endpoint.XHTTP.Path != "/custom" || parsed.Endpoint.XHTTP.Host != "front.example" || parsed.Endpoint.Metadata["flow"] != "" || parsed.Endpoint.TLS.PinnedPeerCertSHA256 != "pin" {
		t.Fatalf("link round trip: %#v, %v", parsed, err)
	}
}

func TestServerXHTTPRejectsInvalidPath(t *testing.T) {
	_, err := serverTunnelEndpoint(config.ServerConfig{Profile: string(tunnel.ProfileVLESSXHTTPTLS), XHTTP: config.ServerXHTTPConfig{Path: "invalid"}})
	if err == nil {
		t.Fatal("accepted invalid XHTTP path")
	}
}
