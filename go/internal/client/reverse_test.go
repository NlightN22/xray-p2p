package client

import (
	"path/filepath"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

func TestApplyClientEndpointConfigAddsReverseRules(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)
	extensionsDir := filepath.Join(dir, layout.ClientConfigDir)
	configFile := filepath.Clean(config.ConfigPath(layout.ClientConfigFileName))

	endpoint := endpointConfig{
		Hostname:   "server.example",
		Port:       8443,
		User:       "reverse.user",
		Password:   "secret",
		ServerName: "server.example",
	}
	if _, err := applyClientEndpointConfig("", configFile, endpoint, true); err != nil {
		t.Fatalf("applyClientEndpointConfig: %v", err)
	}

	doc := compileDesiredDoc(t, configFile, extensionsDir)
	if doc["reverse"] != nil {
		t.Fatal("legacy reverse must not be emitted for the bundled core")
	}
	var registration map[string]any
	for _, raw := range doc["outbounds"].([]any) {
		entry := raw.(map[string]any)
		if entry["tag"] == "reverse-register-reverse-userserver-example.rev" {
			registration = entry
		}
	}
	if registration == nil || registration["protocol"] != "vless" {
		t.Fatal("expected native VLESS reverse registration")
	}
	settings := registration["settings"].(map[string]any)
	if settings["reverse"].(map[string]any)["tag"] != "reverse-userserver-example.rev" || settings["address"] != "server.example" || settings["id"] == "secret" {
		t.Fatalf("reverse identity or dedicated credential was lost: %v", settings)
	}
	rules := extractRoutingRules(t, doc)
	if findRuleWithDomainRule(rules, "full:reverse-userserver-example.rev") != nil {
		t.Fatal("obsolete registration rule survived migration")
	}
	expectedDirect := "direct"
	directRule := findRuleWithInboundAndOutbound(rules, "reverse-userserver-example.rev", expectedDirect)
	if directRule == nil {
		t.Fatalf("expected reverse direct rule, got %+v", rules)
	}
	if directRule["outboundTag"] != expectedDirect {
		t.Fatalf("expected %s outbound, got %+v", expectedDirect, directRule)
	}

	state, err := loadClientInstallState(configFile)
	if err != nil {
		t.Fatalf("load client state: %v", err)
	}
	if _, ok := state.Reverse["reverse-userserver-example.rev"]; !ok {
		t.Fatalf("expected reverse entry in state, got %v", state.Reverse)
	}
}

func findRuleWithDomainRule(rules []any, domain string) map[string]any {
	for _, raw := range rules {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		domains, ok := entry["domain"].([]any)
		if !ok {
			continue
		}
		for _, item := range domains {
			if value, ok := item.(string); ok && value == domain {
				return entry
			}
		}
	}
	return nil
}

func findRuleWithInboundAndOutbound(rules []any, inboundTag string, outboundTag string) map[string]any {
	for _, raw := range rules {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if outboundTag != "" {
			if tag, _ := entry["outboundTag"].(string); tag != outboundTag {
				continue
			}
		}
		inbound, ok := entry["inboundTag"].([]any)
		if !ok {
			continue
		}
		for _, item := range inbound {
			if value, ok := item.(string); ok && value == inboundTag {
				return entry
			}
		}
	}
	return nil
}
