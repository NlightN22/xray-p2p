package client

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xray"
)

func provisionNativeReverse(doc map[string]any, desired clientInstallState, selector endpointSelectorState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnel bool) error {
	version, err := xray.PinnedVersion()
	if err != nil || version != "26.11.9" {
		return err
	}
	return buildNativeReverse(doc, desired, selector, endpointIPs, fullTunnel)
}

func buildNativeReverse(doc map[string]any, desired clientInstallState, selector endpointSelectorState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnel bool) error {
	outbounds, _ := doc["outbounds"].([]any)
	for _, channel := range sortedReverseChannels(selectedClientReverse(desired, selector)) {
		target := channel.EndpointTag
		var endpoint *clientEndpointRecord
		for i := range desired.Endpoints {
			if strings.EqualFold(desired.Endpoints[i].Tag, target) && !desired.Endpoints[i].Disabled {
				endpoint = &desired.Endpoints[i]
				break
			}
		}
		if endpoint == nil {
			return fmt.Errorf("reverse channel %q has no endpoint", channel.Tag)
		}
		ep := *endpoint
		domain := strings.TrimSpace(channel.Domain)
		if domain == "" {
			domain = channel.Tag
		}
		credential, err := identity.ReverseCredential(ep.Password, domain)
		if err != nil {
			return err
		}
		// Registration shares the public TLS listener, but uses a separate VLESS
		// account; forward and reverse accounts cannot be reused in this core.
		if ep.Profile != string(tunnel.ProfileVLESSXHTTPTLS) && ep.Transport != "xhttp" {
			ep.Profile, ep.Protocol, ep.Transport = "", "vless", "tcp"
		}
		ep.Flow = ""
		ep.Tag, ep.Password = "reverse-register-"+channel.Tag, credential
		raw, err := tunnelOutbound(ep, endpointIPs, fullTunnel, false)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		var outbound map[string]any
		if err := json.Unmarshal(encoded, &outbound); err != nil {
			return err
		}
		outbound["settings"] = map[string]any{
			"address": ep.Address, "port": ep.Port, "id": credential,
			"encryption": "none", "reverse": map[string]any{"tag": channel.Tag},
		}
		if fullTunnel {
			ips := uniqueEndpointIPs(endpointIPs[strings.ToLower(endpointHost(ep))])
			if len(ips) > 0 {
				outbound["settings"].(map[string]any)["address"] = ips[0]
			}
		}
		outbounds = append(outbounds, outbound)
	}
	doc["outbounds"] = outbounds
	return nil
}
