package xrayapi

import (
	"errors"
	"net"

	trojanconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/trojanconfig"
)

func trojanFallbacks(inbound map[string]any) ([]*trojanconfig.Fallback, error) {
	settings, _ := inbound["settings"].(map[string]any)
	if settings["fallbacks"] == nil {
		return nil, nil
	}
	entries, ok := settings["fallbacks"].([]any)
	if !ok {
		return nil, errors.New("Trojan fallbacks must be an array")
	}
	result := make([]*trojanconfig.Fallback, 0, len(entries))
	for _, raw := range entries {
		entry, ok := raw.(map[string]any)
		if !ok || len(entry) != 1 {
			return nil, errors.New("runtime Trojan fallback supports only a TCP destination")
		}
		dest := stringFromAny(entry["dest"])
		if _, _, err := net.SplitHostPort(dest); err != nil {
			return nil, errors.New("Trojan fallback requires a host:port destination")
		}
		result = append(result, &trojanconfig.Fallback{Type: "tcp", Dest: dest})
	}
	return result, nil
}
