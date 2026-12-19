package client

import (
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func TestXHTTPSubscriptionGenerationConverges(t *testing.T) {
	server, err := controlplane.BuildSubscription(controlplane.Subscription{
		Profile: "vless-xhttp-tls", Protocol: "vless", Transport: "xhttp", Security: "tls",
		Host: "hub.example", Port: 443, ServerName: "hub.example",
		TLS:        controlplane.TLSMetadata{ServerName: "hub.example"},
		Parameters: map[string]string{"tunnel_port": "443", "xhttp_path": "/custom", "xhttp_mode": "stream-one", "xhttp_host": ""},
	}, time.Now().UTC(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	state := clientInstallState{Endpoints: []clientEndpointRecord{{Tag: "hub", Hostname: "hub.example", User: "alice", Port: 443}}}
	candidate, err := subscriptionCandidate(state, state.Endpoints[0], server, "550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	applied, ok := clientAppliedSubscription(candidate.Endpoints)
	if !ok || applied.Generation != server.Generation {
		t.Fatalf("generation diverged: %#v != %#v", applied, server)
	}
	candidate.Endpoints[0].XHTTP.MaxConnections = 4
	again, err := subscriptionCandidate(candidate, candidate.Endpoints[0], server, "550e8400-e29b-41d4-a716-446655440000")
	if err != nil || again.Endpoints[0].XHTTP.MaxConnections != 4 {
		t.Fatalf("refresh reset local max_connections: %#v, %v", again.Endpoints, err)
	}
}
