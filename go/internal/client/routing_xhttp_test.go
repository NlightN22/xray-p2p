package client

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/extensions"
	"github.com/NlightN22/xray-p2p/go/internal/runtimeapply"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

func TestXHTTPClientProfileRoundTrip(t *testing.T) {
	link, err := tunnel.ParseLink("vless://550e8400-e29b-41d4-a716-446655440000@hub.example:443?type=xhttp&security=tls&sni=hub.example&host=hub.example&path=%2Ftest&mode=stream-one")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := link.Endpoint
	desired := clientInstallState{Endpoints: []clientEndpointRecord{{
		Profile: string(endpoint.Profile), Address: endpoint.Host, Hostname: endpoint.Host,
		Tag: "hub", Port: endpoint.Port, ServerName: endpoint.ServerName,
		Password: tunnel.ActiveCredential(link.User), XHTTP: endpoint.XHTTP,
	}}}
	desired.Endpoints[0].XHTTP.MaxConnections = 1
	path := filepath.Join(t.TempDir(), "xp2p-client.toml")
	if err := desired.save(path); err != nil {
		t.Fatal(err)
	}
	saved, err := loadClientInstallState(path)
	if err != nil {
		t.Fatal(err)
	}
	restored := runtimeDesiredToClientInstallState(runtimeDesired{Endpoints: sanitizeRuntimeEndpoints(saved.Endpoints)})
	ep := restored.Endpoints[0]
	if ep.XHTTP == nil || ep.XHTTP.Path != "/test" || ep.XHTTP.Host != "hub.example" || ep.XHTTP.MaxConnections != 1 || ep.Protocol != "vless" {
		t.Fatalf("XHTTP settings lost during Desired and Live round trip: %+v", ep.XHTTP)
	}
	outbound, err := tunnelOutbound(ep, nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(outbound)
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatal(err)
	}
	if _, exists := entry["mux"]; exists {
		t.Fatal("XHTTP must use the transport XMUX pool")
	}
	if _, err := xrayapi.OutboundFromMap(entry); err != nil {
		t.Fatalf("encode XHTTP runtime outbound: %v", err)
	}
	if binary := os.Getenv("XP2P_XRAY_BIN"); binary != "" {
		data, err := json.Marshal(map[string]any{"outbounds": []any{outbound}})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "xray.json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(binary, "run", "-test", "-config", path).CombinedOutput(); err != nil {
			t.Fatalf("Xray rejected rendered XHTTP config: %v\n%s", err, output)
		}
	}
}

func TestXHTTPGroupFailoverUpdatesRoutingOnly(t *testing.T) {
	desired := clientInstallState{
		Endpoints: []clientEndpointRecord{
			{Tag: "raw-a", Address: "192.0.2.1", Port: 443, Security: "tls", Password: "example"},
			{Tag: "xhttp-b", Address: "192.0.2.2", Port: 443, Profile: string(tunnel.ProfileVLESSXHTTPTLS),
				Password: "550e8400-e29b-41d4-a716-446655440000", XHTTP: &tunnel.XHTTPConfig{Path: "/test"}},
		},
		EndpointGroups: []endpointGroup{{GroupID: "one", Tag: "main", Mode: endpointGroupModeManual, Members: []string{"raw-a", "xhttp-b"}}},
	}
	render := func(active string) []byte {
		t.Helper()
		desired.EndpointGroups[0].ManualActiveTag = active
		cfg := xrayconfig.DefaultClientConfig()
		cfg.Routing.Rules = []map[string]any{{"type": "field", "ruleTag": "main-rule", "outboundTag": "main", "inboundTag": []string{"socks"}}}
		doc, err := buildClientXrayDocWithSelector(cfg, desired, nil, config.Config{}, extensions.Snippets{}, false, endpointSelectorState{})
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before, after := render("raw-a"), render("xhttp-b")
	diff, err := runtimeapply.ClassifyXrayConfigDiff(before, after)
	if err != nil || diff.Kind != runtimeapply.DiffRoutingOnly {
		t.Fatalf("XHTTP failover diff = %v (%s), err = %v", diff.Kind, diff.Reason, err)
	}
}
