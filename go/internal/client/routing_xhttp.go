package client

import (
	"fmt"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

func xhttpProxyOutbound(ep clientEndpointRecord, address string, tls tlsSettings) (any, error) {
	endpoint, err := tunnel.Normalize(tunnel.Endpoint{
		Profile: tunnel.Profile(ep.Profile), Protocol: ep.Protocol, Transport: ep.Transport, Security: ep.Security,
		XHTTP: ep.XHTTP, Metadata: map[string]string{"flow": ep.Flow},
		TLS: tunnel.TLSMetadata{AllowInsecure: ep.AllowInsecure},
	})
	if err != nil {
		return nil, fmt.Errorf("endpoint %s: %w", ep.Tag, err)
	}
	if err := tunnel.ValidateVLESSCredential(ep.Password); err != nil {
		return nil, fmt.Errorf("endpoint %s: %w", ep.Tag, err)
	}
	if len(tls.ALPN) == 0 {
		tls.ALPN = []string{"h2"}
	}
	settings := map[string]any{"path": endpoint.XHTTP.Path, "mode": endpoint.XHTTP.Mode}
	if endpoint.XHTTP.Host != "" {
		settings["host"] = endpoint.XHTTP.Host
	}
	if endpoint.XHTTP.MaxConnections > 0 {
		settings["xmux"] = map[string]any{"maxConnections": endpoint.XHTTP.MaxConnections, "hMaxRequestTimes": 900, "hMaxReusableSecs": 1800}
	}
	return map[string]any{
		"protocol": "vless", "tag": ep.Tag,
		"settings": map[string]any{"vnext": []any{map[string]any{
			"address": address, "port": ep.Port, "users": []any{map[string]any{
				"id": ep.Password, "email": ep.User, "encryption": "none",
			}},
		}}},
		"streamSettings": map[string]any{
			"network": "xhttp", "security": "tls", "tlsSettings": tls, "xhttpSettings": settings,
		},
	}, nil
}
