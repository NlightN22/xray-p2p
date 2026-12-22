package tunnel

import (
	"strings"
	"testing"
)

func TestCommunicationLinkRoundTrip(t *testing.T) {
	for _, raw := range []string{
		"trojan://secret@hub.example:443?security=tls&type=tcp#alice",
		"vless://550e8400-e29b-41d4-a716-446655440000@hub.example:443?encryption=none&security=tls&type=xhttp&path=%2Fx&mode=stream-one#alice",
	} {
		link, err := ParseLink(raw)
		if err != nil {
			t.Fatal(err)
		}
		link.Endpoint.CommunicationPort, link.Endpoint.CommunicationPath = 31000, "/hidden"
		rendered, err := RenderLink(link)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseLink(rendered)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Endpoint.CommunicationPort != 31000 || parsed.Endpoint.CommunicationPath != "/hidden" || len(parsed.Unknown) != 0 {
			t.Fatalf("round trip of %s: %+v unknown=%v", rendered, parsed.Endpoint, parsed.Unknown)
		}
		// Earlier releases skip only x-optional-* parameters.
		if strings.Contains(rendered, "&xp2p_port") || !strings.Contains(rendered, "x-optional-xp2p-port=31000") {
			t.Fatalf("unexpected parameter names: %s", rendered)
		}
	}
}

func TestDefaultCommunicationIsNotStored(t *testing.T) {
	link, err := ParseLink("trojan://secret@hub.example:443?security=tls&x-optional-xp2p-port=62022#alice")
	if err != nil {
		t.Fatal(err)
	}
	if link.Endpoint.CommunicationPort != 0 {
		t.Fatalf("port = %d", link.Endpoint.CommunicationPort)
	}
}

func TestNormalizeCommunicationPath(t *testing.T) {
	for raw, want := range map[string]string{"": "", "/": "", "abc": "/abc", "/a/b/": "/a/b"} {
		if got, err := NormalizeCommunicationPath(raw); err != nil || got != want {
			t.Fatalf("%q: %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"/a b", "/../x", "/a?b", "/control", "/control/x"} {
		if _, err := NormalizeCommunicationPath(raw); err == nil {
			t.Fatalf("%q accepted", raw)
		}
	}
}
