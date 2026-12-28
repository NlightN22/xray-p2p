package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func splitDNSDoc() map[string]any {
	return map[string]any{
		"outbounds": []any{map[string]any{"tag": "direct"}},
		"routing":   map[string]any{"rules": []any{map[string]any{"type": "field", "ruleTag": "managed", "outboundTag": "direct"}}},
	}
}

func TestSplitDNSOffChangesNothing(t *testing.T) {
	doc := splitDNSDoc()
	before, _ := json.Marshal(doc)
	if err := applySplitDNS(doc, config.ServerDNSConfig{}, testScope()); err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(doc); string(after) != string(before) {
		t.Fatalf("document changed: %s", after)
	}
}

func TestSplitDNSRoutesZonesThroughReverse(t *testing.T) {
	doc := splitDNSDoc()
	err := applySplitDNS(doc, config.ServerDNSConfig{
		Servers: []string{"1.1.1.1"}, Users: []string{"anna"},
		Zones: []config.ServerDNSZone{{Domains: []string{"corp.test"}, Server: "10.0.0.53:5353", Via: "office.rev"}},
	}, testScope("office.rev"))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(doc)
	for _, want := range []string{
		`"address":"10.0.0.53"`, `"port":5353`, `"domains":["domain:corp.test"]`, `"inboundTag":["dns-zone-1"],"outboundTag":"office.rev"`,
		`"user":["anna","anna.previous"]`, `"protocol":"dns"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s in %s", want, data)
		}
	}
	rules := doc["routing"].(map[string]any)["rules"].([]any)
	if rules[len(rules)-1].(map[string]any)["ruleTag"] != "managed" {
		t.Error("DNS rules must precede managed rules")
	}
}

func TestSplitDNSRejectsBadInput(t *testing.T) {
	zone := func(server, via string) config.ServerDNSConfig {
		return config.ServerDNSConfig{Servers: []string{"1.1.1.1"}, Zones: []config.ServerDNSZone{{Domains: []string{"corp.test"}, Server: server, Via: via}}}
	}
	for name, cfg := range map[string]config.ServerDNSConfig{
		"zones without servers": {Zones: zone("10.0.0.53", "").Zones},
		"host name":             zone("ns.corp.test", ""),
		"resolver host name":    {Servers: []string{"ns.example.test"}},
		"blank resolver":        {Servers: []string{""}},
		"wildcard only":         {Servers: []string{"1.1.1.1"}, Zones: []config.ServerDNSZone{{Domains: []string{"*."}, Server: "10.0.0.53"}}},
	} {
		if err := applySplitDNS(splitDNSDoc(), cfg, testScope()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
