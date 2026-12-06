package client

import (
	"maps"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayrule"
)

func endpointGroupUsesXHTTP(group endpointGroup, endpoints []clientEndpointRecord) bool {
	for _, endpoint := range endpoints {
		if endpoint.Profile != string(tunnel.ProfileVLESSXHTTPTLS) {
			continue
		}
		for _, member := range group.Members {
			if strings.EqualFold(endpoint.Tag, member) {
				return true
			}
		}
	}
	return false
}

// Keep the hub handlers and their XMUX pools alive across group failover.
func resolveXHTTPGroupRules(rules []any, desired clientInstallState, selector endpointSelectorState, now time.Time) error {
	targets := make(map[string]string)
	for _, rawGroup := range desired.EndpointGroups {
		group, err := rawGroup.normalized()
		if err != nil {
			return err
		}
		if !endpointGroupUsesXHTTP(group, desired.Endpoints) {
			continue
		}
		selected, ok := selectEndpointGroup(group, desired.Endpoints, selector.Groups[strings.ToLower(group.GroupID)], now)
		if !ok {
			continue
		}
		for _, endpoint := range desired.Endpoints {
			if strings.EqualFold(endpoint.Tag, selected) {
				targets[strings.ToLower(group.Tag)] = endpoint.Tag
				break
			}
		}
	}
	for i, raw := range rules {
		rule, _ := raw.(map[string]any)
		groupTag, _ := rule["outboundTag"].(string)
		target, ok := targets[strings.ToLower(groupTag)]
		if !ok {
			continue
		}
		resolved := maps.Clone(rule)
		resolved["outboundTag"] = target
		if ruleTag, _ := rule["ruleTag"].(string); ruleTag != "" {
			resolved["ruleTag"] = xrayrule.EndpointGroup(ruleTag, target)
		}
		rules[i] = resolved
	}
	return nil
}
