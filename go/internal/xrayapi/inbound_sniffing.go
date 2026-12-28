package xrayapi

import (
	"errors"
	"maps"

	proxymanconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/proxymanconfig"
)

var allowedTunnelInboundFields = func() map[string]struct{} {
	fields := maps.Clone(allowedForwardInboundFields)
	fields["sniffing"] = struct{}{}
	return fields
}()

var allowedSniffingFields = map[string]struct{}{
	"enabled":      {},
	"destOverride": {},
	"metadataOnly": {},
	"routeOnly":    {},
}

func inboundSniffing(value any) (*proxymanconfig.SniffingConfig, error) {
	if value == nil {
		return nil, nil
	}
	sniffing, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("inbound sniffing must be an object")
	}
	if err := rejectUnknownKeys(sniffing, allowedSniffingFields, "sniffing"); err != nil {
		return nil, err
	}
	enabled, _ := sniffing["enabled"].(bool)
	metadataOnly, _ := sniffing["metadataOnly"].(bool)
	routeOnly, _ := sniffing["routeOnly"].(bool)
	return &proxymanconfig.SniffingConfig{
		Enabled:             enabled,
		DestinationOverride: stringsFromAny(sniffing["destOverride"]),
		MetadataOnly:        metadataOnly,
		RouteOnly:           routeOnly,
	}, nil
}
