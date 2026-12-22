package tunnel

import (
	"strings"
	"testing"
)

const xmuxTestLink = "vless://550e8400-e29b-41d4-a716-446655440000@vpn.example.com:8443?type=xhttp&security=tls&sni=vpn.example.com&path=%2Fp&mode=auto"

func TestWithXMUXExtraRoundTrip(t *testing.T) {
	link, err := WithXMUXExtra(xmuxTestLink, &XHTTPConfig{MaxConnections: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(link, "extra=") || !strings.Contains(link, "maxConnections") {
		t.Fatalf("extra is missing: %s", link)
	}
	parsed, err := ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Endpoint.XHTTP.MaxConnections != 3 || len(parsed.Unknown["extra"]) != 0 {
		t.Fatalf("unexpected parse result: %+v", parsed.Endpoint.XHTTP)
	}
}

func TestParseLinkRejectsForeignExtra(t *testing.T) {
	for _, extra := range []string{
		"%7B%7D", "%7B%22headers%22%3A%7B%7D%7D", "broken",
		"%7B%22xmux%22%3A%7B%22maxConnections%22%3A1%7D%7D",
	} {
		if _, err := ParseLink(xmuxTestLink + "&extra=" + extra); err == nil {
			t.Errorf("extra %q was accepted", extra)
		}
	}
}
