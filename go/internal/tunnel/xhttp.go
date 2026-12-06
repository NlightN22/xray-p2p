package tunnel

import (
	"fmt"
	"strings"
)

const ProfileVLESSXHTTPTLS Profile = "vless-xhttp-tls"

type XHTTPConfig struct {
	Host           string `json:"host,omitempty" toml:"host,omitempty"`
	Path           string `json:"path" toml:"path"`
	Mode           string `json:"mode,omitempty" toml:"mode,omitempty"`
	MaxConnections int32  `json:"max_connections,omitempty" toml:"max_connections,omitempty"`
}

func normalizeXHTTPEndpoint(endpoint Endpoint) (Endpoint, error) {
	endpoint.Protocol = first(endpoint.Protocol, "vless")
	endpoint.Transport = first(endpoint.Transport, "xhttp")
	endpoint.Security = first(endpoint.Security, "tls")
	if endpoint.Protocol != "vless" || endpoint.Transport != "xhttp" || endpoint.Security != "tls" {
		return Endpoint{}, fmt.Errorf("profile %q requires VLESS over XHTTP with TLS", endpoint.Profile)
	}
	if endpoint.Metadata["flow"] != "" || endpoint.TLS.AllowInsecure {
		return Endpoint{}, fmt.Errorf("profile %q requires an empty VLESS flow and verified TLS", endpoint.Profile)
	}
	if endpoint.XHTTP == nil {
		return Endpoint{}, fmt.Errorf("profile %q requires XHTTP settings", endpoint.Profile)
	}
	settings := *endpoint.XHTTP
	settings.Path = strings.TrimSpace(settings.Path)
	if !strings.HasPrefix(settings.Path, "/") {
		return Endpoint{}, fmt.Errorf("XHTTP path must begin with /")
	}
	settings.Mode = first(settings.Mode, "stream-one")
	switch settings.Mode {
	case "stream-one", "stream-up", "packet-up", "auto":
	default:
		return Endpoint{}, fmt.Errorf("unsupported XHTTP mode %q", settings.Mode)
	}
	if settings.MaxConnections < 0 {
		return Endpoint{}, fmt.Errorf("XHTTP max_connections must be non-negative")
	}
	if settings.MaxConnections == 0 {
		settings.MaxConnections = 1
	}
	endpoint.XHTTP = &settings
	return endpoint, nil
}
