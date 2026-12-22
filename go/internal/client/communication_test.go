package client

import (
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func TestSubscriptionMovesCommunicationAndConverges(t *testing.T) {
	endpoint := clientEndpointRecord{Tag: "proxy-hub", Hostname: "hub.example", Address: "hub.example", Port: 443, User: "alice", Password: "secret", ServerName: "hub.example", Profile: "trojan-tls", Protocol: "trojan", Transport: "tcp", Security: "tls"}
	state := clientInstallState{Endpoints: []clientEndpointRecord{endpoint}}
	moved := endpoint
	moved.CommunicationPort, moved.CommunicationPath = 31000, "/hidden"
	published, ok := clientAppliedSubscription([]clientEndpointRecord{moved})
	if !ok {
		t.Fatal("no subscription")
	}

	candidate, err := subscriptionCandidate(state, endpoint, published, "secret")
	if err != nil {
		t.Fatal(err)
	}
	got := candidate.Endpoints[0]
	if got.communicationPort() != 31000 || got.CommunicationPath != "/hidden" {
		t.Fatalf("settings not adopted: %+v", got)
	}
	applied, _ := clientAppliedSubscription(candidate.Endpoints)
	if applied.Generation != published.Generation {
		t.Fatalf("generation does not converge: %s != %s", applied.Generation, published.Generation)
	}
	rules, err := diagnosticsMarkerRules(candidate.Endpoints)
	if err != nil || rules[0].(map[string]any)["port"] != "31000" {
		t.Fatalf("marker rules: %v, %v", rules, err)
	}
	persisted := runtimeDesiredToClientInstallState(runtimeDesired{Endpoints: sanitizeRuntimeEndpoints(candidate.Endpoints)})
	if persisted.Endpoints[0].CommunicationPath != "/hidden" {
		t.Fatal("runtime metadata lost the settings")
	}

	// A server without the parameters is back on the defaults.
	parameters := map[string]string{"tunnel_port": "443"}
	plain, err := controlplane.BuildSubscription(controlplane.Subscription{Profile: "trojan-tls", Protocol: "trojan", Transport: "tcp", Security: "tls", Host: "hub.example", Port: 443, ServerName: "hub.example", Parameters: parameters}, time.Now().UTC(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	back, err := subscriptionCandidate(candidate, got, plain, "secret")
	if err != nil || back.Endpoints[0].CommunicationPort != 0 || back.Endpoints[0].CommunicationPath != "" {
		t.Fatalf("defaults not restored: %+v, %v", back.Endpoints, err)
	}
}
