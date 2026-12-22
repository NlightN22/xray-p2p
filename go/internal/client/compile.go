package client

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/extensions"
	"github.com/NlightN22/xray-p2p/go/internal/forward"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/redirect"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/version"
	"github.com/NlightN22/xray-p2p/go/internal/xrayassets"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
)

type runtimeMeta struct {
	Role       string                  `json:"role"`
	Version    string                  `json:"version"`
	CompiledAt time.Time               `json:"compiled_at"`
	TunEnabled bool                    `json:"tun_enabled"`
	TunName    string                  `json:"tun_name"`
	TunMTU     int                     `json:"tun_mtu"`
	TunAddr    string                  `json:"tun_addr"`
	TunMode    string                  `json:"tun_mode"`
	RouteTable string                  `json:"route_table,omitempty"`
	PolicyPrio int                     `json:"policy_priority,omitempty"`
	DNSServers []string                `json:"dns_servers,omitempty"`
	FullTag    string                  `json:"full_tunnel_tag,omitempty"`
	XrayAssets config.XrayAssetsConfig `json:"xray_assets,omitempty"`
	Desired    runtimeDesired          `json:"desired"`
	Control    controlplane.Runtime    `json:"control,omitempty"`
}

type runtimeDesired struct {
	Endpoints      []runtimeEndpoint               `json:"endpoints,omitempty"`
	EndpointGroups []endpointGroup                 `json:"endpoint_groups,omitempty"`
	Redirects      []redirect.Rule                 `json:"redirects,omitempty"`
	Reverse        map[string]clientReverseChannel `json:"reverse,omitempty"`
	Forwards       []forward.Rule                  `json:"forwards,omitempty"`
}

type runtimeEndpoint struct {
	Profile              string              `json:"profile,omitempty"`
	Protocol             string              `json:"protocol,omitempty"`
	Transport            string              `json:"transport,omitempty"`
	Security             string              `json:"security,omitempty"`
	XHTTP                *tunnel.XHTTPConfig `json:"xhttp,omitempty"`
	Flow                 string              `json:"flow,omitempty"`
	Hostname             string              `json:"hostname,omitempty"`
	Address              string              `json:"address,omitempty"`
	Tag                  string              `json:"tag,omitempty"`
	Port                 int                 `json:"port,omitempty"`
	User                 string              `json:"user,omitempty"`
	Credential           string              `json:"credential,omitempty"`
	Disabled             bool                `json:"disabled,omitempty"`
	ServerName           string              `json:"server_name,omitempty"`
	AllowInsecure        bool                `json:"allow_insecure,omitempty"`
	PinnedPeerCertSHA256 string              `json:"pinned_peer_cert_sha256,omitempty"`
	VerifyPeerCertByName string              `json:"verify_peer_cert_by_name,omitempty"`
	HeartbeatMode        string              `json:"heartbeat_mode,omitempty"`
	ALPN                 []string            `json:"alpn,omitempty"`
	CommunicationPort    int                 `json:"communication_port,omitempty"`
	CommunicationPath    string              `json:"communication_path,omitempty"`
}

type compiledArtifacts struct {
	XrayJSON []byte
	MetaJSON []byte
}

func compileDesired(configPath string, extensionsDir string) (compiledArtifacts, error) {
	return compileDesiredWithSelector(configPath, extensionsDir, nil)
}

func compileDesiredWithSelector(configPath string, extensionsDir string, selectorOverride *endpointSelectorState) (compiledArtifacts, error) {
	cfg, err := config.Load(config.Options{Path: configPath})
	if err != nil {
		return compiledArtifacts{}, err
	}
	desired, err := loadClientInstallState(configPath)
	if err != nil {
		return compiledArtifacts{}, err
	}
	if err := desired.validateEndpointGroups(); err != nil {
		return compiledArtifacts{}, err
	}
	xrayCfg, err := xrayconfig.LoadClientConfigWithDefaults(configPath)
	if err != nil {
		return compiledArtifacts{}, err
	}
	snips, err := extensions.Load(extensionsDir)
	if err != nil {
		return compiledArtifacts{}, err
	}
	if _, err := xrayassets.FromConfig(cfg.XrayAssets); err != nil {
		return compiledArtifacts{}, err
	}

	fullEnabled := cfg.Client.TunEnabled && strings.EqualFold(strings.TrimSpace(cfg.Client.TunMode), "full")
	activeEndpoints := activeClientEndpoints(desired.Endpoints)
	endpointIPs, err := resolveEndpointIPMapWithCache(context.Background(), activeEndpoints)
	if err != nil {
		return compiledArtifacts{}, err
	}

	selector := endpointSelectorState{}
	if selectorOverride != nil {
		selector = *selectorOverride
	} else {
		selectorPath := filepath.Join(configDirFromPath(configPath), layout.ClientEndpointSelectorStateFileName)
		if liveDir, liveErr := config.LiveRoleDir("client"); liveErr == nil {
			selectorPath = filepath.Join(liveDir, layout.ClientEndpointSelectorStateFileName)
		}
		selector, err = loadEndpointSelectorState(selectorPath)
		if err != nil {
			return compiledArtifacts{}, err
		}
	}
	base, err := buildClientXrayDocWithSelector(xrayCfg, desired, endpointIPs, cfg, snips, fullEnabled, selector)
	if err != nil {
		return compiledArtifacts{}, err
	}

	xrayBytes, err := json.MarshalIndent(base, "", "  ")
	if err != nil {
		return compiledArtifacts{}, fmt.Errorf("encode xray.json: %w", err)
	}
	xrayBytes = append(xrayBytes, '\n')

	meta := runtimeMeta{
		Role:       "client",
		Version:    version.Current(),
		CompiledAt: time.Now().UTC(),
		TunEnabled: cfg.Client.TunEnabled,
		TunName:    strings.TrimSpace(cfg.Client.TunName),
		TunMTU:     cfg.Client.TunMTU,
		TunAddr:    strings.TrimSpace(cfg.Client.TunAddr),
		TunMode:    strings.TrimSpace(cfg.Client.TunMode),
		RouteTable: cfg.Client.RouteTable,
		PolicyPrio: cfg.Client.PolicyPriority,
		DNSServers: cfg.Client.DNSServers,
		FullTag:    strings.TrimSpace(cfg.Client.FullTunnelTag),
		XrayAssets: cfg.XrayAssets,
		Desired: runtimeDesired{
			Endpoints:      sanitizeRuntimeEndpoints(desired.Endpoints),
			EndpointGroups: desired.EndpointGroups,
			Redirects:      desired.Redirects,
			Reverse:        desired.Reverse,
			Forwards:       desired.Forwards,
		},
		Control: buildClientControlRuntime(cfg, desired.Endpoints),
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return compiledArtifacts{}, fmt.Errorf("encode runtime metadata: %w", err)
	}
	metaBytes = append(metaBytes, '\n')

	return compiledArtifacts{XrayJSON: xrayBytes, MetaJSON: metaBytes}, nil
}

func configDirFromPath(path string) string { return filepath.Dir(path) }

func sanitizeRuntimeEndpoints(endpoints []clientEndpointRecord) []runtimeEndpoint {
	if len(endpoints) == 0 {
		return nil
	}
	out := make([]runtimeEndpoint, 0, len(endpoints))
	for _, ep := range endpoints {
		out = append(out, runtimeEndpoint{
			Profile:              strings.TrimSpace(ep.Profile),
			Protocol:             strings.TrimSpace(ep.Protocol),
			Transport:            strings.TrimSpace(ep.Transport),
			Security:             strings.TrimSpace(ep.Security),
			Flow:                 strings.TrimSpace(ep.Flow),
			XHTTP:                ep.XHTTP,
			Hostname:             strings.TrimSpace(ep.Hostname),
			Address:              strings.TrimSpace(ep.Address),
			Tag:                  strings.TrimSpace(ep.Tag),
			Port:                 ep.Port,
			User:                 strings.TrimSpace(ep.User),
			Credential:           strings.TrimSpace(ep.Password),
			Disabled:             ep.Disabled,
			ServerName:           strings.TrimSpace(ep.ServerName),
			AllowInsecure:        ep.AllowInsecure,
			PinnedPeerCertSHA256: strings.TrimSpace(ep.PinnedPeerCertSHA256),
			VerifyPeerCertByName: strings.TrimSpace(ep.VerifyPeerCertByName),
			HeartbeatMode:        string(ep.HeartbeatMode),
			ALPN:                 normalizeALPN(ep.ALPN),
			CommunicationPort:    ep.CommunicationPort,
			CommunicationPath:    ep.CommunicationPath,
		})
	}
	return out
}

func buildClientXrayDoc(xrayCfg xrayconfig.ClientXrayConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, cfg config.Config, snips extensions.Snippets, fullTunnelEnabled bool) (map[string]any, error) {
	return buildClientXrayDocWithSelector(xrayCfg, desired, endpointIPs, cfg, snips, fullTunnelEnabled, endpointSelectorState{})
}

func buildClientXrayDocWithSelector(xrayCfg xrayconfig.ClientXrayConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, cfg config.Config, snips extensions.Snippets, fullTunnelEnabled bool, selector endpointSelectorState) (map[string]any, error) {
	doc := make(map[string]any)

	logs := buildLogs(xrayCfg.Logs)
	for k, v := range logs {
		doc[k] = v
	}

	inboundsDoc := buildClientInboundsWithForwards(xrayCfg, cfg.Client.TunEnabled, cfg.Client.TunName, cfg.Client.TunMTU, desired.Forwards)
	inbounds, _ := inboundsDoc["inbounds"].([]any)
	outbounds, err := buildClientOutboundsWithSelector(xrayCfg, desired, endpointIPs, fullTunnelEnabled, selector)
	if err != nil {
		return nil, err
	}

	probes, err := diagnosticsOutbounds(desired.Endpoints, endpointIPs, fullTunnelEnabled, xrayCfg.ProxyMuxEnabled())
	if err != nil {
		return nil, err
	}
	outbounds = append(outbounds, probes...)

	inboundTags := collectTags(inbounds)
	outboundTags := collectTags(outbounds)

	if err := extensions.ValidateAppendTags("inbounds.append", snips.InboundsAppend, inboundTags); err != nil {
		return nil, err
	}
	if err := extensions.ValidateAppendTags("outbounds.append", snips.OutboundsAppend, outboundTags); err != nil {
		return nil, err
	}
	inbounds = append(inbounds, snips.InboundsAppend...)
	outbounds = append(outbounds, snips.OutboundsAppend...)

	routing, reverse, err := buildClientRoutingWithSelector(xrayCfg.Routing, desired, endpointIPs, fullTunnelEnabled, cfg.Client.FullTunnelTag, snips, selector, xrayCfg.ProxyMuxEnabled())
	if err != nil {
		return nil, err
	}

	doc["inbounds"] = inbounds
	doc["outbounds"] = outbounds
	if len(reverse) > 0 {
		doc["reverse"] = reverse
	}
	doc["routing"] = routing

	activeReverseTags := make(map[string]bool)
	for _, channel := range selectedClientReverse(desired, selector) {
		activeReverseTags[channel.Tag] = true
	}
	if err := provisionNativeReverse(doc, desired, selector, endpointIPs, fullTunnelEnabled); err != nil {
		return nil, err
	}
	if err := extensions.PreserveManagedEgress(doc, xrayCfg.DirectOutbound.Tag); err != nil {
		return nil, err
	}
	if err := extensions.ApplyVLESSReverse(doc, "bridges", activeReverseTags); err != nil {
		return nil, err
	}

	return doc, nil
}

func buildClientOutbounds(cfg xrayconfig.ClientXrayConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnelEnabled bool) ([]any, error) {
	return buildClientOutboundsWithSelector(cfg, desired, endpointIPs, fullTunnelEnabled, endpointSelectorState{})
}

func buildClientOutboundsWithSelector(cfg xrayconfig.ClientXrayConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnelEnabled bool, selector endpointSelectorState) ([]any, error) {
	requireEndpointIPs := fullTunnelEnabled
	endpoints := activeClientEndpoints(desired.Endpoints)
	outbounds := make([]any, 0, len(endpoints)+len(desired.EndpointGroups)+1)
	for _, ep := range endpoints {
		outbound, err := tunnelOutbound(ep, endpointIPs, requireEndpointIPs, cfg.ProxyMuxEnabled())
		if err != nil {
			return nil, err
		}
		outbounds = append(outbounds, outbound)
	}
	for _, rawGroup := range desired.EndpointGroups {
		group, err := rawGroup.normalized()
		if err != nil {
			return nil, err
		}
		if endpointGroupUsesXHTTP(group, desired.Endpoints) {
			outbounds = append(outbounds, map[string]any{"protocol": "blackhole", "tag": group.Tag, "settings": map[string]any{}})
			continue
		}
		selected, ok := selectEndpointGroup(group, desired.Endpoints, selector.Groups[strings.ToLower(group.GroupID)], time.Now().UTC())
		if !ok {
			outbounds = append(outbounds, map[string]any{"protocol": "blackhole", "tag": group.Tag, "settings": map[string]any{}})
			continue
		}
		var target clientEndpointRecord
		for _, endpoint := range desired.Endpoints {
			if strings.EqualFold(endpoint.Tag, selected) {
				target = endpoint
				break
			}
		}
		target.Tag = group.Tag
		outbound, err := tunnelOutbound(target, endpointIPs, requireEndpointIPs, cfg.ProxyMuxEnabled())
		if err != nil {
			return nil, err
		}
		outbounds = append(outbounds, outbound)
	}
	direct := cfg.DirectOutbound
	if tag := strings.TrimSpace(direct.Tag); tag != "" {
		outbounds = append(outbounds, freedomOutbound(tag, direct, direct.SendThrough))
	}
	return outbounds, nil
}

func buildClientRouting(cfg xrayconfig.RoutingConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnelEnabled bool, fullTunnelTag string, snips extensions.Snippets) (map[string]any, map[string]any, error) {
	return buildClientRoutingWithSelector(cfg, desired, endpointIPs, fullTunnelEnabled, fullTunnelTag, snips, endpointSelectorState{}, false)
}

func buildClientRoutingWithSelector(cfg xrayconfig.RoutingConfig, desired clientInstallState, endpointIPs map[string]fullTunnelEndpointIPs, fullTunnelEnabled bool, fullTunnelTag string, snips extensions.Snippets, selector endpointSelectorState, muxEnabled bool) (map[string]any, map[string]any, error) {
	routing := map[string]any{
		"domainStrategy": strings.TrimSpace(cfg.DomainStrategy),
	}

	activeEndpoints := activeClientEndpoints(desired.Endpoints)
	activeRedirects := activeClientRedirectsWithGroups(desired.Redirects, desired.Endpoints, desired.EndpointGroups)
	activeReverseRules := selectedClientReverse(desired, selector)

	ensureIPs := fullTunnelEnabled
	bypassRules, err := endpointBypassRules(activeEndpoints, endpointIPs, ensureIPs)
	if err != nil {
		return nil, nil, err
	}

	systemRules := make([]any, 0, len(activeEndpoints)+len(activeReverseRules)*2)
	systemRules = append(systemRules, buildClientReverseRules(activeReverseRules)...)
	markerRules, err := diagnosticsMarkerRulesWithMux(desired.Endpoints, muxEnabled)
	if err != nil {
		return nil, nil, err
	}
	systemRules = append(systemRules, markerRules...)

	managedRules := make([]any, 0, len(cfg.Rules)+len(activeRedirects))
	for _, rule := range cfg.Rules {
		managedRules = append(managedRules, rule)
	}
	managedRules = append(managedRules, redirect.BuildXrayRules("client", activeRedirects)...)

	rules := make([]any, 0, len(bypassRules)+len(systemRules)+len(snips.RoutingAfterSystem)+len(managedRules)+len(snips.RoutingAfterManaged)+1)
	rules = append(rules, bypassRules...)
	rules = append(rules, systemRules...)
	rules = append(rules, snips.RoutingAfterSystem...)
	rules = append(rules, managedRules...)
	rules = append(rules, snips.RoutingAfterManaged...)
	if fullTunnelEnabled {
		if rule := fullTunnelRule(fullTunnelTag); rule != nil {
			rules = append(rules, rule)
		}
	}
	if err := resolveXHTTPGroupRules(rules, desired, selector, time.Now().UTC()); err != nil {
		return nil, nil, err
	}
	routing["rules"] = rules

	reverseObj := make(map[string]any)
	updateReverseBridges(reverseObj, sortedReverseChannels(desired.Reverse))
	if len(reverseObj) == 0 {
		reverseObj = nil
	}

	return routing, reverseObj, nil
}

func collectTags(items []any) map[string]struct{} {
	tags := make(map[string]struct{})
	for _, raw := range items {
		var tag string
		switch outbound := raw.(type) {
		case map[string]any:
			tag, _ = outbound["tag"].(string)
		case trojanProxyOutbound:
			tag = outbound.Tag
		}
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		tags[tag] = struct{}{}
	}
	return tags
}
