package server

import (
	"reflect"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func TestControlRoutePrecedesEveryRule(t *testing.T) {
	user := map[string]any{"type": "field", "domain": []string{"domain:ru"}, "outboundTag": "away"}
	doc := map[string]any{
		"outbounds": []any{map[string]any{"tag": "direct"}},
		"routing":   map[string]any{"rules": []any{user}},
	}
	cfg := config.ServerConfig{Port: "22340", PreviousCommunicationPort: "62022"}
	if err := applyControlRoute(doc, cfg, "trojan-in"); err != nil {
		t.Fatal(err)
	}
	rules := doc["routing"].(map[string]any)["rules"].([]any)
	first := rules[0].(map[string]any)
	if first["port"] != "22340,62022" || first["outboundTag"] != controlOutboundTag ||
		!reflect.DeepEqual(first["inboundTag"], []string{"trojan-in"}) {
		t.Fatalf("control rule = %v", first)
	}
	out := doc["outbounds"].([]any)[1].(map[string]any)
	if out["tag"] != controlOutboundTag || out["settings"].(map[string]any)["redirect"] != "127.0.0.1:0" {
		t.Fatalf("control outbound = %v", out)
	}
	if len(rules) != 2 || !reflect.DeepEqual(rules[1], user) {
		t.Fatalf("user rules changed: %v", rules)
	}
	if err := applyControlRoute(doc, cfg, "trojan-in"); err == nil {
		t.Fatal("expected the reserved outbound tag to be refused")
	}
}
