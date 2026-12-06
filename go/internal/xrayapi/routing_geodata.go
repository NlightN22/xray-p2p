package xrayapi

import (
	"fmt"

	commonserial "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonserial"
	routerconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routerconfig"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// encodeGeodataRoutingRule uses the custom DomainRule and IPRule wrappers
// introduced in Xray 26.11.9. The legacy builder validates the common fields.
func encodeGeodataRoutingRule(rule *routerconfig.RoutingRule) (*commonserial.TypedMessage, error) {
	wireRule := proto.CloneOf(rule)
	wireRule.Domain = nil
	wireRule.Geoip = nil
	data, err := proto.Marshal(wireRule)
	if err != nil {
		return nil, fmt.Errorf("encode Xray routing rule: %w", err)
	}
	for _, domain := range rule.GetDomain() {
		value, err := proto.Marshal(domain)
		if err != nil {
			return nil, fmt.Errorf("encode Xray routing domain: %w", err)
		}
		data = appendRoutingMessage(data, 2, appendRoutingMessage(nil, 2, value))
	}
	for _, geo := range rule.GetGeoip() {
		for _, cidr := range geo.GetCidr() {
			value, err := proto.Marshal(cidr)
			if err != nil {
				return nil, fmt.Errorf("encode Xray routing CIDR: %w", err)
			}
			custom := appendRoutingMessage(nil, 1, value)
			data = appendRoutingMessage(data, 10, appendRoutingMessage(nil, 2, custom))
		}
	}
	return &commonserial.TypedMessage{
		Type:  "xray.app.router.Config",
		Value: appendRoutingMessage(nil, 2, data),
	}, nil
}

func appendRoutingMessage(data []byte, field protowire.Number, value []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(data, field, protowire.BytesType), value)
}
