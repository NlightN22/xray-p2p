package extensions

import (
	"fmt"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xray"
)

// ApplyVLESSReverse replaces legacy registration with explicitly provisioned
// VLESS reverse resources while retaining the existing data-plane rules.
func ApplyVLESSReverse(doc map[string]any, legacyKey string, activeTags map[string]bool) error {
	reverse, _ := doc["reverse"].(map[string]any)
	if len(reverse) == 0 {
		return nil
	}
	resources, _ := doc["outbounds"].([]any)
	if legacyKey == "portals" {
		resources, _ = doc["inbounds"].([]any)
	}
	provisioned := make(map[string]int)
	for _, raw := range resources {
		entry, _ := raw.(map[string]any)
		if entry["protocol"] != "vless" {
			continue
		}
		settings, _ := entry["settings"].(map[string]any)
		if legacyKey == "bridges" {
			if err := countVLESSReverse(provisioned, entry, settings); err != nil {
				return err
			}
			continue
		}
		for _, key := range []string{"clients", "users"} {
			users, _ := settings[key].([]any)
			for _, rawUser := range users {
				user, _ := rawUser.(map[string]any)
				if err := countVLESSReverse(provisioned, entry, user); err != nil {
					return err
				}
			}
		}
	}
	if len(provisioned) == 0 {
		version, err := xray.PinnedVersion()
		if err != nil {
			return err
		}
		if version != "26.11.9" {
			return nil
		}
		if len(activeTags) != 0 {
			return fmt.Errorf("Xray %s requires provisioned VLESS reverse resources for active legacy channels", version)
		}
	}
	for tag := range activeTags {
		if provisioned[tag] < 1 || (legacyKey == "bridges" && provisioned[tag] != 1) {
			return fmt.Errorf("reverse migration requires one provisioned VLESS resource for active channel %q", tag)
		}
	}
	legacy, _ := reverse[legacyKey].([]any)
	domains := make(map[string]string, len(legacy))
	for _, raw := range legacy {
		entry, _ := raw.(map[string]any)
		tag, _ := entry["tag"].(string)
		domain, _ := entry["domain"].(string)
		domains[tag] = domain
		if !activeTags[tag] && provisioned[tag] > 0 {
			return fmt.Errorf("reverse migration would activate disabled channel %q", tag)
		}
	}

	routing, _ := doc["routing"].(map[string]any)
	rules, _ := routing["rules"].([]any)
	retained := make([]any, 0, len(rules))
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		if !legacyReverseRegistration(rule, legacyKey, domains) {
			retained = append(retained, raw)
		}
	}
	routing["rules"] = retained
	delete(doc, "reverse")
	return nil
}

func countVLESSReverse(tags map[string]int, resource, settings map[string]any) error {
	reverse, _ := settings["reverse"].(map[string]any)
	if reverse == nil {
		return nil
	}
	tag, _ := reverse["tag"].(string)
	if tag == "" {
		return fmt.Errorf("VLESS reverse registration requires a channel tag")
	}
	id, _ := settings["id"].(string)
	if err := tunnel.ValidateVLESSCredential(id); err != nil {
		return fmt.Errorf("reverse channel %q: %w", tag, err)
	}
	stream, _ := resource["streamSettings"].(map[string]any)
	switch stream["security"] {
	case "tls", "reality":
	default:
		if resource["tag"] != "reverse-registration" || resource["listen"] != "127.0.0.1" {
			return fmt.Errorf("reverse channel %q requires a TLS or REALITY registration transport", tag)
		}
	}
	tags[tag]++
	return nil
}

func legacyReverseRegistration(rule map[string]any, key string, domains map[string]string) bool {
	// Compiler-generated registration rules carry one synthetic full domain
	// and no destination or protocol restriction beyond that domain.
	for k := range rule {
		switch k {
		case "type", "ruleTag", "domain", "inboundTag", "outboundTag", "user":
		default:
			return false
		}
	}
	matches := func(tag string) bool {
		domain := domains[tag]
		values, ok := rule["domain"].([]string)
		_, known := domains[tag]
		return ok && known && len(values) == 1 && values[0] == "full:"+domain
	}
	if key == "portals" {
		tag, _ := rule["outboundTag"].(string)
		return matches(tag)
	}
	inbound, _ := rule["inboundTag"].([]string)
	return len(inbound) == 1 && matches(inbound[0])
}
