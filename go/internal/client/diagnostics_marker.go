package client

import (
	"fmt"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayrule"
)

const (
	DiagnosticsMarkerPort = 62022
	diagnosticsMarkerMax  = 65535
)

func markerIPForIndex(index int) (string, error) {
	if index < 0 || index >= diagnosticsMarkerMax {
		return "", fmt.Errorf("marker index %d is out of range", index)
	}
	value := index + 1
	octet2 := value / 256
	octet3 := value % 256
	return fmt.Sprintf("127.255.%d.%d", octet2, octet3), nil
}

func diagnosticsMarkerRules(endpoints []clientEndpointRecord) ([]any, error) {
	return diagnosticsMarkerRulesWithMux(endpoints, false)
}

func hasSeparateDiagnosticsOutbound(ep clientEndpointRecord, muxEnabled bool) bool {
	return muxEnabled && ep.Profile != string(tunnel.ProfileVLESSXHTTPTLS) &&
		ep.Transport != "xhttp" && !(ep.Protocol == "vless" && strings.HasPrefix(ep.Flow, "xtls-rprx-vision"))
}

func diagnosticsOutboundTag(endpointTag string) string {
	return xrayrule.DiagnosticsMarker("client", endpointTag) + "-probe"
}

func diagnosticsMarkerRulesWithMux(endpoints []clientEndpointRecord, muxEnabled bool) ([]any, error) {
	rules := make([]any, 0, len(endpoints))
	for idx, ep := range endpoints {
		if ep.Disabled {
			continue
		}
		markerIP, err := markerIPForIndex(idx)
		if err != nil {
			return nil, fmt.Errorf("allocate diagnostics marker for %s: %w", ep.Tag, err)
		}
		outboundTag := ep.Tag
		if hasSeparateDiagnosticsOutbound(ep, muxEnabled) {
			outboundTag = diagnosticsOutboundTag(ep.Tag)
		}
		rules = append(rules, map[string]any{
			"type":        "field",
			"ruleTag":     xrayrule.DiagnosticsMarker("client", outboundTag),
			"ip":          []string{markerIP + "/32"},
			"port":        fmt.Sprintf("%d", ep.communicationPort()),
			"outboundTag": outboundTag,
		})
	}
	return rules, nil
}

// Diagnostics use fresh hub TCP connections so they can observe recovery
// independently of a data connection established before the outage.
func diagnosticsOutbounds(endpoints []clientEndpointRecord, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnelEnabled, muxEnabled bool) ([]any, error) {
	var outbounds []any
	for _, ep := range activeClientEndpoints(endpoints) {
		if !hasSeparateDiagnosticsOutbound(ep, muxEnabled) {
			continue
		}
		ep.Tag = diagnosticsOutboundTag(ep.Tag)
		outbound, err := tunnelOutbound(ep, endpointIPs, fullTunnelEnabled, false)
		if err != nil {
			return nil, err
		}
		outbounds = append(outbounds, outbound)
	}
	return outbounds, nil
}
