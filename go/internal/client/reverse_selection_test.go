package client

import "testing"

func TestNativeReverseFollowsGroupWithoutChangingChannelIdentity(t *testing.T) {
	desired := clientInstallState{
		Endpoints: []clientEndpointRecord{
			{Tag: "hub-a", Address: "192.0.2.1", Port: 443, Password: "secret-a", Security: "tls"},
			{Tag: "hub-b", Address: "192.0.2.2", Port: 443, Password: "secret-b", Security: "tls"},
		},
		EndpointGroups: []endpointGroup{{GroupID: "group", Tag: "hubs", Mode: endpointGroupModeManual, Members: []string{"hub-a", "hub-b"}, ManualActiveTag: "hub-a"}},
		Reverse:        map[string]clientReverseChannel{"channel": {Tag: "channel", Domain: "channel", GroupTag: "hubs"}},
	}
	for _, selected := range []string{"hub-a", "hub-b"} {
		desired.EndpointGroups[0].ManualActiveTag = selected
		channels := selectedClientReverse(desired, endpointSelectorState{})
		if len(channels) != 1 || channels["channel"].EndpointTag != selected || channels["channel"].Tag != "channel" {
			t.Fatalf("reverse channel did not follow %s: %v", selected, channels)
		}
		doc := map[string]any{"outbounds": []any{}}
		if err := buildNativeReverse(doc, desired, endpointSelectorState{}, nil, false); err != nil {
			t.Fatal(err)
		}
		entries := doc["outbounds"].([]any)
		if len(entries) != 1 {
			t.Fatalf("expected one group registration, got %d", len(entries))
		}
		settings := entries[0].(map[string]any)["settings"].(map[string]any)
		wantAddress := desired.Endpoints[0].Address
		if selected == "hub-b" {
			wantAddress = desired.Endpoints[1].Address
		}
		if settings["address"] != wantAddress || settings["reverse"].(map[string]any)["tag"] != "channel" {
			t.Fatal("reverse failover lost address or portal identity")
		}
	}
	desired.EndpointGroups[0].Mode = endpointGroupModeDisabled
	if len(selectedClientReverse(desired, endpointSelectorState{})) != 0 {
		t.Fatal("disabled group retained a reverse registration")
	}
}
