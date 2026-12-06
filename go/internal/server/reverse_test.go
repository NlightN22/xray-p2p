//go:build windows || linux

package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

func TestCompileIncludesReverseChannels(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)

	if err := os.WriteFile(config.ConfigPath(layout.ServerConfigFileName), []byte("[server]\n"), 0o644); err != nil {
		t.Fatalf("write server config: %v", err)
	}
	configDir := filepath.Join(dir, layout.ServerConfigDir)

	doc := map[string]any{
		serverReverseStateKey: map[string]serverReverseChannel{
			"alphaedge-example.rev": {
				UserID: "alpha",
				Host:   "edge.example",
				Tag:    "alphaedge-example.rev",
				Domain: "alphaedge-example.rev",
			},
		},
	}
	if err := writeServerStateDoc(pendingConfigPath(), doc); err != nil {
		t.Fatalf("write reverse state: %v", err)
	}

	compiled := compileDesiredDoc(t, pendingConfigPath(), configDir)
	if compiled["reverse"] != nil {
		t.Fatal("legacy reverse section survived migration")
	}
	portals := unownedReverseOutbounds(compiled)
	if len(portals) != 1 || portals[0]["tag"] != "alphaedge-example.rev" {
		t.Fatalf("unowned channel must remain unavailable: %v", portals)
	}
	if hasRuleWithDomainAndOutbound(extractRoutingRules(t, compiled), "full:alphaedge-example.rev", "alphaedge-example.rev") {
		t.Fatal("obsolete registration route survived migration")
	}
}

func TestCompileOrdersReverseChannelsByTag(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)

	if err := os.WriteFile(config.ConfigPath(layout.ServerConfigFileName), []byte("[server]\n"), 0o644); err != nil {
		t.Fatalf("write server config: %v", err)
	}
	configDir := filepath.Join(dir, layout.ServerConfigDir)
	doc := map[string]any{
		serverReverseStateKey: map[string]serverReverseChannel{
			"bravo.rev": {UserID: "bravo", Host: "edge.example", Tag: "bravo.rev", Domain: "bravo.rev"},
			"alpha.rev": {UserID: "alpha", Host: "edge.example", Tag: "alpha.rev", Domain: "alpha.rev"},
		},
	}
	if err := writeServerStateDoc(pendingConfigPath(), doc); err != nil {
		t.Fatalf("write reverse state: %v", err)
	}

	compiled := compileDesiredDoc(t, pendingConfigPath(), configDir)
	portals := unownedReverseOutbounds(compiled)
	if len(portals) != 2 || portals[0]["tag"] != "alpha.rev" || portals[1]["tag"] != "bravo.rev" {
		t.Fatalf("reverse placeholders lost deterministic ordering: %v", portals)
	}
}

func TestCompileUnownedReverseChannelCannotRegister(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)

	if err := os.WriteFile(config.ConfigPath(layout.ServerConfigFileName), []byte("[server]\n"), 0o644); err != nil {
		t.Fatalf("write server config: %v", err)
	}
	doc := map[string]any{
		serverReverseStateKey: map[string]serverReverseChannel{
			"alpha.rev": {UserID: "alpha", Host: "edge.example", Tag: "alpha.rev", Domain: "alpha.rev"},
		},
	}
	if err := writeServerStateDoc(pendingConfigPath(), doc); err != nil {
		t.Fatalf("write reverse state: %v", err)
	}

	compiled := compileDesiredDoc(t, pendingConfigPath(), filepath.Join(dir, layout.ServerConfigDir))
	if hasRuleWithDomainAndOutbound(extractRoutingRules(t, compiled), "full:alpha.rev", "alpha.rev") {
		t.Fatal("unowned channel retained a legacy registration route")
	}
	if entries := unownedReverseOutbounds(compiled); len(entries) != 1 || entries[0]["tag"] != "alpha.rev" {
		t.Fatal("unowned channel is not blocked")
	}
}

func hasRuleWithDomainAndOutbound(rules []any, domain string, outboundTag string) bool {
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		tag, _ := rule["outboundTag"].(string)
		if tag != outboundTag {
			continue
		}
		for _, value := range extractStringSlice(rule["domain"]) {
			if value == domain {
				return true
			}
		}
	}
	return false
}

func unownedReverseOutbounds(doc map[string]any) []map[string]any {
	entries := []map[string]any{}
	for _, raw := range doc["outbounds"].([]any) {
		entry := raw.(map[string]any)
		if entry["protocol"] == "blackhole" {
			entries = append(entries, entry)
		}
	}
	return entries
}
