package xrayapi

import (
	"fmt"

	commonserial "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonserial"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// encodeGeodataRules uses the custom DomainRule and IPRule wrappers introduced
// in Xray 26.11.9.
func encodeGeodataRules(rules []parsedRule) (*commonserial.TypedMessage, error) {
	var config []byte
	for _, rule := range rules {
		data, err := encodeGeodataRule(rule)
		if err != nil {
			return nil, err
		}
		config = appendRoutingMessage(config, 2, data)
	}
	return &commonserial.TypedMessage{Type: "xray.app.router.Config", Value: config}, nil
}

func encodeGeodataRule(rule parsedRule) ([]byte, error) {
	wireRule := proto.CloneOf(rule.base)
	wireRule.Domain = nil
	wireRule.Geoip = nil
	wireRule.SourceGeoip = nil
	data, err := proto.Marshal(wireRule)
	if err != nil {
		return nil, fmt.Errorf("encode Xray routing rule: %w", err)
	}
	for _, domain := range rule.base.GetDomain() {
		value, err := proto.Marshal(domain)
		if err != nil {
			return nil, fmt.Errorf("encode Xray routing domain: %w", err)
		}
		data = appendRoutingMessage(data, 2, appendRoutingMessage(nil, 2, value))
	}
	for _, site := range rule.sites {
		value := appendRoutingString(appendRoutingString(nil, 1, site.file), 2, site.code)
		value = appendRoutingString(value, 3, site.attrs)
		data = appendRoutingMessage(data, 2, appendRoutingMessage(nil, 1, value))
	}
	if data, err = appendIPRules(data, 10, rule.ips); err != nil {
		return nil, err
	}
	return appendIPRules(data, 11, rule.sourceIPs)
}

func appendIPRules(data []byte, field protowire.Number, rules []ipRule) ([]byte, error) {
	for _, rule := range rules {
		if rule.cidr == nil {
			value := appendRoutingString(appendRoutingString(nil, 1, rule.file), 2, rule.code)
			if rule.reverse {
				value = appendRoutingBool(value, 3)
			}
			data = appendRoutingMessage(data, field, appendRoutingMessage(nil, 1, value))
			continue
		}
		cidr, err := proto.Marshal(rule.cidr)
		if err != nil {
			return nil, fmt.Errorf("encode Xray routing CIDR: %w", err)
		}
		custom := appendRoutingMessage(nil, 1, cidr)
		if rule.reverse {
			custom = appendRoutingBool(custom, 2)
		}
		data = appendRoutingMessage(data, field, appendRoutingMessage(nil, 2, custom))
	}
	return data, nil
}

func appendRoutingString(data []byte, field protowire.Number, value string) []byte {
	if value == "" {
		return data
	}
	return protowire.AppendString(protowire.AppendTag(data, field, protowire.BytesType), value)
}

func appendRoutingBool(data []byte, field protowire.Number) []byte {
	return protowire.AppendVarint(protowire.AppendTag(data, field, protowire.VarintType), 1)
}

func appendRoutingMessage(data []byte, field protowire.Number, value []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(data, field, protowire.BytesType), value)
}
