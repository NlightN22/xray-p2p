package extensions

import "testing"

func TestApplyVLESSReversePreservesDataRoutes(t *testing.T) {
	registration := map[string]any{"domain": []string{"full:bridge.example"}, "inboundTag": []string{"bridge"}, "outboundTag": "hub"}
	data := map[string]any{"inboundTag": []string{"bridge"}, "outboundTag": "direct"}
	doc := map[string]any{
		"reverse":   map[string]any{"bridges": []any{map[string]any{"tag": "bridge", "domain": "bridge.example"}}},
		"routing":   map[string]any{"rules": []any{registration, data}},
		"outbounds": []any{map[string]any{"protocol": "vless", "streamSettings": map[string]any{"security": "tls"}, "settings": map[string]any{"id": "550e8400-e29b-41d4-a716-446655440000", "reverse": map[string]any{"tag": "bridge"}}}},
	}
	if err := ApplyVLESSReverse(doc, "bridges", map[string]bool{"bridge": true, "another": true}); err == nil {
		t.Fatal("partial provisioning must fail")
	}
	if doc["reverse"] == nil {
		t.Fatal("failed migration changed the document")
	}
	if err := ApplyVLESSReverse(doc, "bridges", map[string]bool{"bridge": true}); err != nil {
		t.Fatal(err)
	}
	if doc["reverse"] != nil {
		t.Fatal("legacy reverse block was retained")
	}
	rules := doc["routing"].(map[string]any)["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["outboundTag"] != "direct" {
		t.Fatal("reverse data route was lost")
	}
}

func TestApplyVLESSReversePreservesPortalACL(t *testing.T) {
	legacy := map[string]any{"domain": []string{"full:portal.example"}, "outboundTag": "portal", "user": []string{"router"}}
	acl := map[string]any{"ip": []string{"10.10.0.0/24"}, "outboundTag": "portal", "user": []string{"allowed"}}
	doc := map[string]any{
		"reverse": map[string]any{"portals": []any{map[string]any{"tag": "portal", "domain": "portal.example"}}},
		"routing": map[string]any{"rules": []any{legacy, acl}},
		"inbounds": []any{map[string]any{"protocol": "vless", "streamSettings": map[string]any{"security": "tls"}, "settings": map[string]any{"clients": []any{
			map[string]any{"id": "550e8400-e29b-41d4-a716-446655440000", "reverse": map[string]any{"tag": "portal"}},
		}}}},
	}
	if err := ApplyVLESSReverse(doc, "portals", nil); err == nil {
		t.Fatal("migration would activate a disabled portal")
	}
	if err := ApplyVLESSReverse(doc, "portals", map[string]bool{"portal": true}); err != nil {
		t.Fatal(err)
	}
	rules := doc["routing"].(map[string]any)["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["user"].([]string)[0] != "allowed" {
		t.Fatal("portal data ACL was lost")
	}
}
