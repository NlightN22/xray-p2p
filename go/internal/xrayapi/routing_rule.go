package xrayapi

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	commonnet "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonnet"
)

func parseNetworks(values []string) ([]commonnet.Network, error) {
	var result []commonnet.Network
	for _, name := range values {
		switch strings.ToLower(name) {
		case "tcp":
			result = append(result, commonnet.Network_TCP)
		case "udp":
			result = append(result, commonnet.Network_UDP)
		default:
			return nil, fmt.Errorf("unsupported routing network %q", name)
		}
	}
	return result, nil
}

func parsePortRange(value string) (uint32, uint32, error) {
	left, right, ok := strings.Cut(strings.TrimSpace(value), "-")
	if !ok {
		port, err := parsePort(left)
		return port, port, err
	}
	from, err := parsePort(left)
	if err != nil {
		return 0, 0, err
	}
	to, err := parsePort(right)
	if err != nil {
		return 0, 0, err
	}
	if from > to {
		return 0, 0, fmt.Errorf("invalid port range %q", value)
	}
	return from, to, nil
}

func parsePort(value string) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("invalid port %q", value)
	}
	return uint32(n), nil
}

func ipBytes(ip net.IP) []byte {
	if v4 := ip.To4(); v4 != nil {
		return []byte(v4)
	}
	return []byte(ip.To16())
}

func cloneRuleMap(rule map[string]any) map[string]any {
	buf, err := json.Marshal(rule)
	if err != nil {
		return rule
	}
	var cloned map[string]any
	if err := json.Unmarshal(buf, &cloned); err != nil {
		return rule
	}
	return cloned
}
