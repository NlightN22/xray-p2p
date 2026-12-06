package xrayapi

import (
	"errors"
	"net"

	"google.golang.org/protobuf/encoding/protowire"
)

func freedomFinalRules(raw any) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	rules, ok := raw.([]any)
	if !ok {
		return nil, errors.New("freedom finalRules must be an array")
	}
	var data []byte
	for _, rawRule := range rules {
		rule, ok := rawRule.(map[string]any)
		if !ok || len(rule) != 2 || rule["action"] != "allow" {
			return nil, errors.New("runtime freedom finalRules supports only explicit IP allow rules")
		}
		ips := stringsFromAny(rule["ip"])
		if len(ips) == 0 {
			return nil, errors.New("freedom finalRules requires IP CIDRs")
		}
		var encoded []byte
		for _, value := range ips {
			_, network, err := net.ParseCIDR(value)
			if err != nil {
				return nil, err
			}
			prefix, _ := network.Mask.Size()
			cidr := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), ipBytes(network.IP))
			cidr = protowire.AppendVarint(protowire.AppendTag(cidr, 2, protowire.VarintType), uint64(prefix))
			custom := appendRoutingMessage(nil, 1, cidr)
			encoded = appendRoutingMessage(encoded, 4, appendRoutingMessage(nil, 2, custom))
		}
		data = appendRoutingMessage(data, 8, encoded)
	}
	return data, nil
}
