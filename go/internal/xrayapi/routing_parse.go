package xrayapi

import (
	"errors"
	"fmt"
	"strings"

	commonserial "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonserial"
	routerconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routerconfig"
)

var supportedRoutingRuleFields = map[string]struct{}{
	"type":        {},
	"ruleTag":     {},
	"outboundTag": {},
	"ip":          {},
	"domain":      {},
	"domains":     {},
	"port":        {},
	"source":      {},
	"sourceIP":    {},
	"sourcePort":  {},
	"inboundTag":  {},
	"user":        {},
	"protocol":    {},
	"network":     {},
}

// parsedRule keeps plain values in base and the geodata-only forms beside it.
type parsedRule struct {
	base           *routerconfig.RoutingRule
	sites          []siteRule
	ips, sourceIPs []ipRule
}

// ValidateRoutingRules reports whether every rule can be sent through the API.
func ValidateRoutingRules(rules []map[string]any) error {
	_, err := routingMessage(rules, true)
	return err
}

func routingMessage(rules []map[string]any, geodata bool) (*commonserial.TypedMessage, error) {
	parsed := make([]parsedRule, 0, len(rules))
	config := &routerconfig.Config{}
	for _, rule := range rules {
		if geodata {
			item, err := parseRoutingRule(rule)
			if err != nil {
				return nil, err
			}
			parsed = append(parsed, item)
			continue
		}
		item, err := routingRuleFromMap(rule)
		if err != nil {
			return nil, err
		}
		config.Rule = append(config.Rule, item)
	}
	if geodata {
		return encodeGeodataRules(parsed)
	}
	return typedMessage(config)
}

// routingRuleFromMap builds the message understood by cores without geodata
// rule wrappers.
func routingRuleFromMap(rule map[string]any) (*routerconfig.RoutingRule, error) {
	parsed, err := parseRoutingRule(rule)
	if err != nil {
		return nil, err
	}
	plain := func(rules []ipRule) bool {
		for _, item := range rules {
			if item.cidr == nil || item.reverse {
				return false
			}
		}
		return true
	}
	if len(parsed.sites) > 0 || !plain(parsed.ips) || !plain(parsed.sourceIPs) {
		return nil, errors.New("routing geodata conditions require Xray 26.11.9")
	}
	return parsed.base, nil
}

func parseRoutingRule(rule map[string]any) (parsedRule, error) {
	var parsed parsedRule
	for key := range rule {
		if _, ok := supportedRoutingRuleFields[key]; !ok {
			return parsed, fmt.Errorf("unsupported routing rule field %q", key)
		}
	}
	if typ, _ := rule["type"].(string); !strings.EqualFold(strings.TrimSpace(typ), "field") {
		return parsed, errors.New("only field routing rules are supported")
	}
	ruleTag, _ := rule["ruleTag"].(string)
	if ruleTag == "" || ruleTag != strings.TrimSpace(ruleTag) {
		return parsed, errors.New("routing ruleTag is required")
	}
	outboundTag, _ := rule["outboundTag"].(string)
	if outboundTag == "" || outboundTag != strings.TrimSpace(outboundTag) {
		return parsed, errors.New("routing outboundTag is required")
	}
	base := &routerconfig.RoutingRule{
		RuleTag:   ruleTag,
		TargetTag: &routerconfig.RoutingRule_Tag{Tag: outboundTag},
	}
	parsed.base = base

	lists := map[string][]string{}
	for _, key := range []string{"domain", "domains", "ip", "source", "sourceIP", "inboundTag", "user", "protocol", "network"} {
		values, err := ruleStrings(rule, key)
		if err != nil {
			return parsed, err
		}
		lists[key] = values
	}
	// Xray lets the second spelling win over the first.
	if rule["domains"] != nil {
		lists["domain"] = lists["domains"]
	}
	if rule["sourceIP"] != nil {
		lists["source"] = lists["sourceIP"]
	}

	var err error
	if base.Domain, parsed.sites, err = parseRuleDomains(lists["domain"]); err != nil {
		return parsed, err
	}
	if parsed.ips, err = parseRuleIPs(lists["ip"]); err != nil {
		return parsed, err
	}
	if parsed.sourceIPs, err = parseRuleIPs(lists["source"]); err != nil {
		return parsed, err
	}
	base.Geoip = plainGeoIP(parsed.ips)
	base.SourceGeoip = plainGeoIP(parsed.sourceIPs)
	if base.PortList, err = parsePortList(rule["port"]); err != nil {
		return parsed, err
	}
	if base.SourcePortList, err = parsePortList(rule["sourcePort"]); err != nil {
		return parsed, err
	}
	base.InboundTag = lists["inboundTag"]
	base.UserEmail = lists["user"]
	base.Protocol = lists["protocol"]
	base.Networks, err = parseNetworks(lists["network"])
	return parsed, err
}

func plainGeoIP(rules []ipRule) []*routerconfig.GeoIP {
	var cidrs []*routerconfig.CIDR
	for _, rule := range rules {
		if rule.cidr != nil && !rule.reverse {
			cidrs = append(cidrs, rule.cidr)
		}
	}
	if len(cidrs) == 0 {
		return nil
	}
	return []*routerconfig.GeoIP{{Cidr: cidrs}}
}
