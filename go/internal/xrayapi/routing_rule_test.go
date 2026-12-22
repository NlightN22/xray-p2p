package xrayapi

import (
	"strings"
	"testing"

	routerconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routerconfig"
)

func TestRoutingRuleFromMapConvertsManagedRule(t *testing.T) {
	rule, err := routingRuleFromMap(map[string]any{
		"type":        "field",
		"ruleTag":     "xp2p-test",
		"outboundTag": "proxy-alpha",
		"domains":     []any{"full:app.example"},
		"ip":          []any{"10.0.0.0/24"},
		"port":        "443",
		"inboundTag":  []any{"socks-in"},
	})
	if err != nil {
		t.Fatalf("routingRuleFromMap: %v", err)
	}
	if rule.GetRuleTag() != "xp2p-test" || rule.GetTag() != "proxy-alpha" {
		t.Fatalf("unexpected tags: %+v", rule)
	}
	if len(rule.GetDomain()) != 1 || rule.GetDomain()[0].GetType() != routerconfig.Domain_Full || rule.GetDomain()[0].GetValue() != "app.example" {
		t.Fatalf("unexpected domains: %+v", rule.GetDomain())
	}
	if len(rule.GetGeoip()) != 1 || len(rule.GetGeoip()[0].GetCidr()) != 1 || rule.GetGeoip()[0].GetCidr()[0].GetPrefix() != 24 {
		t.Fatalf("unexpected geoip: %+v", rule.GetGeoip())
	}
	if rule.GetPortList() == nil || len(rule.GetPortList().GetRange()) != 1 || rule.GetPortList().GetRange()[0].GetFrom() != 443 {
		t.Fatalf("unexpected port list: %+v", rule.GetPortList())
	}
	if len(rule.GetInboundTag()) != 1 || rule.GetInboundTag()[0] != "socks-in" {
		t.Fatalf("unexpected inbound tags: %+v", rule.GetInboundTag())
	}
}

func TestRoutingRuleFromMapRejectsUnsupportedRule(t *testing.T) {
	_, err := routingRuleFromMap(map[string]any{
		"type":          "field",
		"ruleTag":       "xp2p-test",
		"outboundTag":   "proxy-alpha",
		"balancerTag":   "balancer",
		"domainMatcher": "mph",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

// The Windows direct rules match by network only and are re-added by runtime apply.
func TestRoutingRuleFromMapConvertsNetworkRule(t *testing.T) {
	rule, err := routingRuleFromMap(map[string]any{
		"type": "field", "ruleTag": "xp2p-test", "outboundTag": "direct", "network": "tcp,udp",
	})
	if err != nil {
		t.Fatalf("routingRuleFromMap: %v", err)
	}
	if got := rule.GetNetworks(); len(got) != 2 || got[0].String() != "TCP" || got[1].String() != "UDP" {
		t.Fatalf("networks = %v", got)
	}
}

func TestRoutingRuleFromMapRejectsUnsupportedNetwork(t *testing.T) {
	for _, network := range []string{"unix", "tcp,sctp", "quic"} {
		_, err := routingRuleFromMap(map[string]any{
			"type": "field", "ruleTag": "xp2p-test", "outboundTag": "direct", "network": network,
		})
		if err == nil || !strings.Contains(err.Error(), "unsupported routing network") {
			t.Errorf("network %q: %v", network, err)
		}
	}
}
