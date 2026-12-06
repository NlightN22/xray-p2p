package extensions

import (
	"reflect"
	"testing"
)

func TestManagedEgressPreservesForwardAndReverseReachability(t *testing.T) {
	custom := map[string]any{"tag": "user-owned", "protocol": "freedom", "settings": map[string]any{"domainStrategy": "UseIPv4"}}
	doc := map[string]any{"outbounds": []any{
		map[string]any{"tag": "direct", "protocol": "freedom", "sendThrough": "192.0.2.1", "settings": map[string]any{"domainStrategy": "UseIP"}},
		custom,
	}}
	if err := PreserveManagedEgress(doc, "direct"); err != nil {
		t.Fatal(err)
	}
	entries := doc["outbounds"].([]any)
	direct := entries[0].(map[string]any)
	settings := direct["settings"].(map[string]any)
	want := []any{map[string]any{"action": "allow", "ip": []string{"0.0.0.0/0", "::/0"}}}
	if !reflect.DeepEqual(settings["finalRules"], want) || settings["domainStrategy"] != "UseIP" || direct["sendThrough"] != "192.0.2.1" {
		t.Fatal("migration changed existing direct settings or narrowed reverse destination reachability")
	}
	if !reflect.DeepEqual(entries[1], custom) {
		t.Fatal("migration rewrote an unmanaged outbound")
	}
}
