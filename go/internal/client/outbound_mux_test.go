package client

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
	proxyman "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/proxymanconfig"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
	"google.golang.org/protobuf/proto"
)

func TestClientProxyMux(t *testing.T) {
	desired := clientInstallState{
		Endpoints: []clientEndpointRecord{
			{Tag: "hub-a", Address: "192.0.2.1", Port: 443, Password: "example", Security: "tls", ServerName: "a.example"},
			{Tag: "hub-b", Address: "192.0.2.2", Port: 443, Password: "example", Security: "tls", ServerName: "b.example"},
			{Tag: "hub-c", Address: "192.0.2.3", Port: 443, Protocol: "vless", Password: "550e8400-e29b-41d4-a716-446655440000", Security: "tls", ServerName: "c.example"},
		},
		EndpointGroups: []endpointGroup{{GroupID: "g1", Tag: "group-main", Members: []string{"hub-a", "hub-b", "hub-c"}}},
	}
	for _, selected := range []string{"hub-a", "hub-b", "hub-c"} {
		t.Run(selected, func(t *testing.T) {
			desired.EndpointGroups[0].Mode = endpointGroupModeManual
			desired.EndpointGroups[0].ManualActiveTag = selected
			cfg := xrayconfig.DefaultClientConfig()
			enabled := renderMuxTestOutbounds(t, cfg, desired)
			disable := false
			cfg.MuxEnabled = &disable
			disabled := renderMuxTestOutbounds(t, cfg, desired)
			for i, out := range enabled {
				tag := out["tag"]
				if i < 4 {
					if out["streamSettings"].(map[string]any)["tlsSettings"].(map[string]any)["useSystemCA"] != true {
						t.Fatalf("outbound %v lost operating-system certificate trust", tag)
					}
					cfg, err := xrayapi.OutboundFromMap(out)
					if err != nil {
						t.Fatalf("runtime outbound %v: %v", tag, err)
					}
					var sender proxyman.SenderConfig
					if err := proto.Unmarshal(cfg.SenderSettings.Value, &sender); err != nil {
						t.Fatal(err)
					}
					mux := sender.GetMultiplexSettings()
					if !mux.GetEnabled() || mux.GetConcurrency() != 128 || mux.GetXudpConcurrency() != -1 || mux.GetXudpProxyUDP443() != "skip" {
						t.Fatalf("runtime outbound %v mux = %v", tag, mux)
					}
					if disabled[i]["mux"].(map[string]any)["enabled"] != false {
						t.Fatalf("outbound %v ignored explicit opt-out", tag)
					}
					delete(out, "mux")
					delete(disabled[i], "mux")
				}
				if !reflect.DeepEqual(out, disabled[i]) {
					t.Fatalf("opt-out changed other fields for outbound %v", tag)
				}
			}
		})
	}
}

func renderMuxTestOutbounds(t *testing.T, cfg xrayconfig.ClientXrayConfig, desired clientInstallState) []map[string]any {
	t.Helper()
	out, err := buildClientOutbounds(cfg, desired, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"outbounds": out})
	if err != nil {
		t.Fatal(err)
	}
	if binary := os.Getenv("XP2P_XRAY_BIN"); binary != "" {
		path := filepath.Join(t.TempDir(), "xray.json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command(binary, "run", "-test", "-config", path).CombinedOutput(); err != nil {
			t.Fatalf("Xray rejected rendered config: %v\n%s", err, output)
		}
	}
	var doc struct{ Outbounds []map[string]any }
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Outbounds) != 5 {
		t.Fatalf("outbound count = %d, want 5", len(doc.Outbounds))
	}
	return doc.Outbounds
}
