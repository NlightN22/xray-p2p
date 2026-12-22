package runtimeapply

import (
	"net/netip"
	"reflect"
)

var diagnosticsMarkers = netip.MustParsePrefix("127.255.0.0/16")

// markerReassigned reports that only the diagnostics marker address of a rule
// changed. Markers follow the channel order, so a new channel can move them.
func markerReassigned(current, candidate map[string]any) bool {
	if !isMarkerRule(current) || !isMarkerRule(candidate) || len(current) != len(candidate) {
		return false
	}
	for key, value := range current {
		if key != "ip" && !reflect.DeepEqual(value, candidate[key]) {
			return false
		}
	}
	return true
}

func isMarkerRule(rule map[string]any) bool {
	ips, _ := rule["ip"].([]any)
	if len(ips) != 1 {
		return false
	}
	raw, _ := ips[0].(string)
	prefix, err := netip.ParsePrefix(raw)
	return err == nil && prefix.IsSingleIP() && diagnosticsMarkers.Contains(prefix.Addr())
}
