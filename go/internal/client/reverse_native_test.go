package client

import (
	"reflect"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/extensions"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

func TestNativeReversePreservesEndpointsAndDisabledChannels(t *testing.T) {
	desired := clientInstallState{Endpoints: []clientEndpointRecord{
		{Tag: "hub-a", Address: "192.0.2.1", Port: 443, Password: "secret", Security: "tls", ServerName: "hub.example"},
	}, Reverse: map[string]clientReverseChannel{
		"active":   {Tag: "active", Domain: "shared-registration.example", EndpointTag: "hub-a"},
		"disabled": {Tag: "disabled", Domain: "disabled", EndpointTag: "hub-a", Disabled: true},
	}}
	forward, err := tunnelOutbound(desired.Endpoints[0], nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"outbounds": []any{forward}, "reverse": map[string]any{
		"bridges": []any{map[string]any{"tag": "active", "domain": "shared-registration.example"}, map[string]any{"tag": "disabled", "domain": "disabled"}},
	}, "routing": map[string]any{"rules": buildClientReverseRules(desired.Reverse)}}
	if err := buildNativeReverse(doc, desired, endpointSelectorState{}, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := extensions.ApplyVLESSReverse(doc, "bridges", map[string]bool{"active": true}); err != nil {
		t.Fatal(err)
	}
	outbounds := doc["outbounds"].([]any)
	if len(outbounds) != 2 || !reflect.DeepEqual(outbounds[0], forward) || doc["reverse"] != nil {
		t.Fatal("migration changed the forward endpoint or activated a disabled channel")
	}
	registration := outbounds[1].(map[string]any)
	settings := registration["settings"].(map[string]any)
	id, _ := identity.ReverseCredential("secret", "shared-registration.example")
	if settings["id"] != id || settings["address"] != "192.0.2.1" || settings["port"] != 443 {
		t.Fatal("registration lost endpoint identity or credentials")
	}
	if _, err := xrayapi.OutboundFromMap(registration); err != nil {
		t.Fatalf("runtime registration: %v", err)
	}
}

func TestNativeReversePreservesXHTTPRegistrationTransport(t *testing.T) {
	desired := clientInstallState{
		Endpoints: []clientEndpointRecord{{Tag: "hub", Profile: string(tunnel.ProfileVLESSXHTTPTLS), Protocol: "vless", Transport: "xhttp", Security: "tls",
			Address: "192.0.2.1", Port: 443, Password: "secret", ServerName: "hub.example", PinnedPeerCertSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			XHTTP: &tunnel.XHTTPConfig{Path: "/existing", Mode: "stream-one", Host: "front.example", MaxConnections: 1}}},
		Reverse: map[string]clientReverseChannel{"channel": {Tag: "channel", Domain: "shared.example", EndpointTag: "hub"}},
	}
	doc := map[string]any{"outbounds": []any{}}
	if err := buildNativeReverse(doc, desired, endpointSelectorState{}, nil, false); err != nil {
		t.Fatal(err)
	}
	registration := doc["outbounds"].([]any)[0].(map[string]any)
	stream := registration["streamSettings"].(map[string]any)
	xhttp := stream["xhttpSettings"].(map[string]any)
	tls := stream["tlsSettings"].(map[string]any)
	if stream["network"] != "xhttp" || xhttp["path"] != "/existing" || xhttp["host"] != "front.example" || tls["serverName"] != "hub.example" || tls["pinnedPeerCertSha256"] != desired.Endpoints[0].PinnedPeerCertSHA256 {
		t.Fatal("native registration replaced XHTTP or changed endpoint TLS settings")
	}
	if _, err := xrayapi.OutboundFromMap(registration); err != nil {
		t.Fatalf("native XHTTP runtime encoding: %v", err)
	}
}

func TestNativeReverseAcceptsLegacyOmittedRegistrationDomain(t *testing.T) {
	desired := clientInstallState{
		Endpoints: []clientEndpointRecord{{Tag: "hub", Address: "192.0.2.1", Port: 443, Password: "secret", Security: "tls"}},
		Reverse:   map[string]clientReverseChannel{"legacy": {Tag: "legacy", EndpointTag: "hub"}},
	}
	doc := map[string]any{"outbounds": []any{}, "reverse": map[string]any{"bridges": []any{
		map[string]any{"tag": "legacy", "domain": ""},
	}}, "routing": map[string]any{"rules": buildClientReverseRules(desired.Reverse)}}
	if err := buildNativeReverse(doc, desired, endpointSelectorState{}, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := extensions.ApplyVLESSReverse(doc, "bridges", map[string]bool{"legacy": true}); err != nil {
		t.Fatal(err)
	}
	rules := doc["routing"].(map[string]any)["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["outboundTag"] != directRandomTag() {
		t.Fatal("omitted legacy domain left an obsolete registration rule or lost reverse data egress")
	}
	settings := doc["outbounds"].([]any)[0].(map[string]any)["settings"].(map[string]any)
	want, _ := identity.ReverseCredential("secret", "legacy")
	if settings["id"] != want || desired.Reverse["legacy"].Domain != "" {
		t.Fatal("legacy registration fallback changed its input or credential identity")
	}
}
