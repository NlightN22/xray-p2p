package client

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func TestSubscriptionCandidateRetainsXHTTPParameters(t *testing.T) {
	state := clientInstallState{Endpoints: []clientEndpointRecord{{Tag: "hub", Hostname: "hub.example", User: "alice"}}}
	sub := controlplane.Subscription{Profile: "vless-xhttp-tls", Protocol: "vless", Transport: "xhttp", Security: "tls", Host: "hub.example", Port: 443,
		Parameters: map[string]string{"xhttp_path": "/custom", "xhttp_mode": "stream-one", "xhttp_host": "front.example"}}
	candidate, err := subscriptionCandidate(state, state.Endpoints[0], sub, "550e8400-e29b-41d4-a716-446655440000")
	if err != nil {
		t.Fatal(err)
	}
	ep := candidate.Endpoints[0]
	if ep.Tag != "hub" || ep.Transport != "xhttp" || ep.XHTTP == nil || ep.XHTTP.Path != "/custom" || ep.XHTTP.Host != "front.example" || ep.Flow != "" {
		t.Fatalf("subscription lost XHTTP transport: %#v", ep)
	}
}
