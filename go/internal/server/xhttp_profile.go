package server

import (
	"fmt"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

func serverTunnelEndpoint(cfg config.ServerConfig) (tunnel.Endpoint, error) {
	endpoint, err := tunnel.DefaultProfile(tunnel.Profile(strings.TrimSpace(cfg.Profile)))
	if err != nil || endpoint.XHTTP == nil {
		return endpoint, err
	}
	if cfg.XHTTP.Path != "" {
		endpoint.XHTTP.Path = cfg.XHTTP.Path
	}
	if cfg.XHTTP.Mode != "" {
		endpoint.XHTTP.Mode = cfg.XHTTP.Mode
	}
	endpoint.XHTTP.Host = cfg.XHTTP.Host
	return tunnel.Normalize(endpoint)
}

func configureServerXHTTP(inbounds []any, cfg config.ServerConfig, tag string) error {
	endpoint, err := serverTunnelEndpoint(cfg)
	if err != nil {
		return err
	}
	for _, raw := range inbounds {
		inbound, _ := raw.(map[string]any)
		if inbound["tag"] != tag {
			continue
		}
		settings := inbound["settings"].(map[string]any)
		for _, raw := range settings["clients"].([]any) {
			user := raw.(map[string]any)
			if err := tunnel.ValidateVLESSCredential(fmt.Sprint(user["id"])); err != nil {
				return fmt.Errorf("XHTTP user %v: %w", user["email"], err)
			}
			delete(user, "flow")
		}
		stream := inbound["streamSettings"].(map[string]any)
		stream["network"] = "xhttp"
		stream["tlsSettings"].(map[string]any)["alpn"] = []string{"h2"}
		stream["xhttpSettings"] = map[string]any{
			"path": endpoint.XHTTP.Path, "mode": endpoint.XHTTP.Mode, "host": endpoint.XHTTP.Host,
		}
		return nil
	}
	return fmt.Errorf("managed XHTTP inbound %q not found", tag)
}

func buildXHTTPLink(params trojanLinkParams, credential, label string) (string, error) {
	if err := tunnel.ValidateVLESSCredential(credential); err != nil {
		return "", err
	}
	endpoint, err := tunnel.DefaultProfile(tunnel.ProfileVLESSXHTTPTLS)
	if err != nil {
		return "", err
	}
	endpoint.Host, endpoint.Port, endpoint.ServerName = params.host, params.port, params.host
	endpoint.XHTTP = params.xhttp
	endpoint.TLS = tunnel.TLSMetadata{ALPN: []string{"h2"}, PinnedPeerCertSHA256: params.pinnedPeerSHA256, VerifyPeerCertByName: params.verifyPeerCertName}
	return tunnel.RenderLink(tunnel.Link{Endpoint: endpoint, User: tunnel.User{UserLabel: label, Credential: credential}})
}
