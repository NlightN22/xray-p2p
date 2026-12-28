package server

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

const (
	splitDNSOutboundTag = "dns-out"
	splitDNSQueryTag    = "dns-public"
	splitDNSBlockTag    = "dns-blocked"
)

// applySplitDNS answers port 53 traffic of tunnel users on the server: listed
// zones by their own resolver, every other name by the public ones. It changes
// nothing while server.dns.servers is empty.
func applySplitDNS(doc map[string]any, cfg config.ServerDNSConfig, scope splitDNSScope) error {
	if len(cfg.Servers) == 0 {
		if len(cfg.Zones) > 0 || len(cfg.Users) > 0 {
			return errors.New("server.dns requires servers for other names")
		}
		return nil
	}
	outbounds, _ := doc["outbounds"].([]any)
	known := collectTags(outbounds)
	for _, tag := range []string{splitDNSOutboundTag, splitDNSBlockTag} {
		if _, taken := known[tag]; taken {
			return fmt.Errorf("server.dns: outbound tag %s is already used", tag)
		}
	}
	for _, tag := range scope.reverseTags {
		known[strings.ToLower(tag)] = struct{}{}
	}
	public, err := publicResolvers(cfg.Servers)
	if err != nil {
		return err
	}

	blocked := false
	var servers, rules []any
	var zoneDomains []any
	for index, zone := range cfg.Zones {
		domains, err := dnsDomains(zone.Domains)
		if err != nil {
			return fmt.Errorf("server.dns zone %d: %w", index+1, err)
		}
		address, port, err := dnsEndpoint(zone.Server)
		if err != nil {
			return fmt.Errorf("server.dns zone %d: %w", index+1, err)
		}
		via := strings.TrimSpace(zone.Via)
		if via == "" {
			via = scope.directTag
		}
		if _, ok := known[strings.ToLower(via)]; !ok {
			// Removing a user must not break the configuration; the zone fails closed.
			logging.Warn("split DNS zone is blocked: its outbound does not exist", "outbound", via)
			via, blocked = splitDNSBlockTag, true
		}
		tag := "dns-zone-" + strconv.Itoa(index+1)
		// finalQuery keeps internal names away from the public resolvers.
		entry := map[string]any{"address": address, "domains": domains, "tag": tag, "skipFallback": true, "finalQuery": true}
		if port != 0 {
			entry["port"] = port
		}
		servers = append(servers, entry)
		rules = append(rules, map[string]any{"type": "field", "ruleTag": "xp2p-" + tag, "inboundTag": []any{tag}, "outboundTag": via})
		zoneDomains = append(zoneDomains, domains...)
	}
	for _, resolver := range public {
		servers = append(servers, resolver.entry())
	}

	intercept := map[string]any{
		"type": "field", "ruleTag": "xp2p-dns-intercept", "inboundTag": []any{scope.inboundTag},
		"port": "53", "network": "tcp,udp", "outboundTag": splitDNSOutboundTag,
	}
	if len(cfg.Users) > 0 {
		intercept["user"] = dnsUsers(cfg.Users, scope.users)
	}
	rules = append(rules,
		map[string]any{"type": "field", "ruleTag": "xp2p-" + splitDNSQueryTag, "inboundTag": []any{splitDNSQueryTag}, "outboundTag": scope.directTag},
		intercept)

	// Only addresses can be resolved here. Other record types of a zone get an
	// empty answer; the rest go to the resolver the client asked.
	handling := []any{map[string]any{"action": "hijack", "qType": "1,28"}}
	if len(zoneDomains) > 0 {
		handling = append(handling, map[string]any{"action": "return", "domain": zoneDomains})
	}
	handling = append(handling, map[string]any{"action": "direct"})
	// "direct" leaves the dns outbound without routing, so it may only ever
	// reach the first public resolver, never an address the client chose.
	outbounds = append(outbounds, map[string]any{
		"tag": splitDNSOutboundTag, "protocol": "dns",
		"settings": map[string]any{"rules": handling, "rewriteAddress": public[0].address, "rewritePort": public[0].portOr53()},
	})
	if blocked {
		outbounds = append(outbounds, map[string]any{"tag": splitDNSBlockTag, "protocol": "blackhole"})
	}
	doc["outbounds"] = outbounds
	doc["dns"] = map[string]any{"tag": splitDNSQueryTag, "servers": servers}
	routing := ensureObject(doc, "routing")
	routing["rules"] = insertAfter(extractInterfaceSlice(routing["rules"]), scope.afterSystem, rules)
	return nil
}

func dnsEndpoint(value string) (string, int, error) {
	value = strings.TrimSpace(value)
	if net.ParseIP(value) != nil {
		return value, 0, nil
	}
	host, rawPort, err := net.SplitHostPort(value)
	if err == nil && net.ParseIP(host) != nil {
		if port, err := strconv.Atoi(rawPort); err == nil && port > 0 && port < 65536 {
			return host, port, nil
		}
	}
	return "", 0, fmt.Errorf("server %q must be an IP address with an optional port", value)
}

// collectFirstTag returns the tag of the default outbound.
func collectFirstTag(outbounds []any) string {
	for _, raw := range outbounds {
		if outbound, ok := raw.(map[string]any); ok {
			if tag, _ := outbound["tag"].(string); tag != "" {
				return tag
			}
		}
	}
	return ""
}
