package xrayapi

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestParseRoutingRuleKeepsEveryCondition(t *testing.T) {
	for name, port := range map[string]any{"float": float64(123), "number": json.Number("123"), "string": "123"} {
		rule, err := routingRuleFromMap(map[string]any{
			"type": "field", "ruleTag": "r", "outboundTag": "direct",
			"source": []any{"192.168.1.0/24"}, "port": port, "sourcePort": "80,443",
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := rule.GetPortList().GetRange(); len(got) != 1 || got[0].GetFrom() != 123 {
			t.Fatalf("%s: port list = %v", name, got)
		}
		if len(rule.GetSourceGeoip()) != 1 || len(rule.GetSourcePortList().GetRange()) != 2 {
			t.Fatalf("%s: rule = %v", name, rule)
		}
	}
}

func TestParseRoutingRuleRejectsWhatItCannotExpress(t *testing.T) {
	for name, extra := range map[string]map[string]any{
		"attrs":       {"attrs": map[string]any{}},
		"number item": {"user": []any{float64(1)}},
		"port object": {"port": true},
		"bad ip":      {"ip": []any{"host.example"}},
		"dotless":     {"domain": []any{"dotless:"}},

		"empty port":        {"port": ""},
		"comma port":        {"port": ","},
		"empty source port": {"sourcePort": " "},
		"empty network":     {"network": ""},
		"empty user":        {"user": []any{""}},
		"empty inbound":     {"inboundTag": ""},
		"empty protocol":    {"protocol": []any{}},
		"empty ip":          {"ip": []any{""}},
		"empty source":      {"source": ""},
		"empty domain":      {"domain": []any{""}},
		"padded list":       {"inboundTag": "a, b"},
		"padded network":    {"network": "tcp, udp"},
		"padded outbound":   {"outboundTag": " direct"},
		"empty attr":        {"domain": []any{"geosite:cn@"}},
		"double attr":       {"domain": []any{"geosite:cn@@ads"}},
	} {
		rule := map[string]any{"type": "field", "ruleTag": "r", "outboundTag": "direct"}
		for key, value := range extra {
			rule[key] = value
		}
		if err := ValidateRoutingRules([]map[string]any{rule}); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestRoutingMessageEncodesGeodataReferencesAndAllRules(t *testing.T) {
	rule := func(tag string) map[string]any {
		return map[string]any{
			"type": "field", "ruleTag": tag, "outboundTag": "direct",
			"ip": []any{"geoip:!ru"}, "domain": []any{"geosite:category-ru@Ads"},
		}
	}
	message, err := routingMessage([]map[string]any{rule("one"), rule("two")}, true)
	if err != nil {
		t.Fatal(err)
	}
	rules := wireMessages(t, message.Value, 2)
	if len(rules) != 2 {
		t.Fatalf("rules = %d", len(rules))
	}
	// DomainRule.geosite is field 1; IPRule.geoip is field 1.
	site := wireMessages(t, wireMessages(t, wireMessages(t, rules[0], 2)[0], 1)[0], 2)
	if string(site[0]) != "CATEGORY-RU" {
		t.Fatalf("geosite code = %q", site[0])
	}
	geoip := wireMessages(t, wireMessages(t, rules[0], 10)[0], 1)[0]
	if string(wireMessages(t, geoip, 1)[0]) != "geoip.dat" || string(wireMessages(t, geoip, 2)[0]) != "RU" {
		t.Fatalf("geoip rule = %x", geoip)
	}
	if _, err := routingMessage([]map[string]any{rule("one")}, false); err == nil {
		t.Fatal("legacy encoding must reject geodata references")
	}
}

func wireMessages(t *testing.T, data []byte, field protowire.Number) [][]byte {
	t.Helper()
	var result [][]byte
	for len(data) > 0 {
		number, typ, n := protowire.ConsumeTag(data)
		if n < 0 {
			t.Fatal("invalid tag")
		}
		data = data[n:]
		n = protowire.ConsumeFieldValue(number, typ, data)
		if n < 0 {
			t.Fatal("invalid value")
		}
		if number == field && typ == protowire.BytesType {
			value, _ := protowire.ConsumeBytes(data)
			result = append(result, value)
		}
		data = data[n:]
	}
	return result
}
