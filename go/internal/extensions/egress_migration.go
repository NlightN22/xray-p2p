package extensions

import (
	"encoding/json"
	"fmt"

	"github.com/NlightN22/xray-p2p/go/internal/xray"
)

// PreserveManagedEgress retains the pre-upgrade direct and reverse forwarding behavior.
// Routing and inbound access policies still decide which traffic may use it.
func PreserveManagedEgress(doc map[string]any, managedTags ...string) error {
	version, err := xray.PinnedVersion()
	if err != nil || version != "26.11.9" {
		return err
	}
	managed := make(map[string]bool)
	for _, tag := range managedTags {
		managed[tag] = true
	}
	outbounds, _ := doc["outbounds"].([]any)
	for i, raw := range outbounds {
		data, err := json.Marshal(raw)
		if err != nil {
			return fmt.Errorf("encode managed outbound: %w", err)
		}
		var entry map[string]any
		if err := json.Unmarshal(data, &entry); err != nil {
			return err
		}
		tag, _ := entry["tag"].(string)
		if !managed[tag] || entry["protocol"] != "freedom" {
			continue
		}
		settings, _ := entry["settings"].(map[string]any)
		if settings == nil {
			settings = make(map[string]any)
		}
		settings["finalRules"] = []any{map[string]any{"action": "allow", "ip": []string{"0.0.0.0/0", "::/0"}}}
		entry["settings"] = settings
		outbounds[i] = entry
	}
	doc["outbounds"] = outbounds
	return nil
}
