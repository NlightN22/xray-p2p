package client

import (
	"reflect"
	"testing"
)

func TestEndpointBypassRulesIgnoreResolverOrder(t *testing.T) {
	endpoints := []clientEndpointRecord{{Hostname: "hub.example", Tag: "proxy-hub"}}
	build := func(ips ...string) []any {
		t.Helper()
		rules, err := endpointBypassRules(endpoints, map[string]fullTunnelEndpointIPs{"hub.example": {IPv4: ips}}, true)
		if err != nil {
			t.Fatal(err)
		}
		return rules
	}
	if !reflect.DeepEqual(build("192.0.2.2", "192.0.2.1"), build("192.0.2.1", "192.0.2.2")) {
		t.Fatal("rotated DNS answers changed the rules")
	}
}
