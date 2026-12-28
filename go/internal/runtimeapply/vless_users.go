package runtimeapply

import (
	"context"
	"errors"
	"strings"
)

// vlessUserApplier is needed for VLESS accounts: their flow and reverse tag do
// not fit the password-only Trojan call.
type vlessUserApplier interface {
	AddVLESSInboundUser(ctx context.Context, inboundTag string, client map[string]any) error
}

func addInboundUser(ctx context.Context, applier InboundUserApplier, change InboundUserChange) error {
	// Trojan clients carry a password, VLESS clients only an id.
	if stringField(change.User, "password") != "" || stringField(change.User, "id") == "" {
		return applier.AddInboundUser(ctx, change.InboundTag, change.Email, change.Password)
	}
	vless, ok := applier.(vlessUserApplier)
	if !ok {
		return errors.New("applier cannot add VLESS users")
	}
	return vless.AddVLESSInboundUser(ctx, change.InboundTag, change.User)
}

// HasReverseUsers reports whether replacing the inbound would drop reverse
// tunnels: Xray removes their outbounds with the inbound, while the open client
// connections survive and never register again.
func HasReverseUsers(inbound map[string]any) bool {
	protocol, _ := inbound["protocol"].(string)
	if !strings.EqualFold(strings.TrimSpace(protocol), "vless") {
		return false
	}
	settings, _ := inbound["settings"].(map[string]any)
	clients, _ := settings["clients"].([]any)
	for _, raw := range clients {
		if client, ok := raw.(map[string]any); ok && client["reverse"] != nil {
			return true
		}
	}
	return false
}

func reverseTag(client map[string]any) string {
	reverse, _ := client["reverse"].(map[string]any)
	return stringField(reverse, "tag")
}

// sharedReverseTags lists reverse tags with more than one holder on either side.
func sharedReverseTags(sides ...[]map[string]any) map[string]bool {
	shared := map[string]bool{}
	for _, clients := range sides {
		seen := map[string]bool{}
		for _, client := range clients {
			if tag := reverseTag(client); tag != "" {
				shared[tag] = shared[tag] || seen[tag]
				seen[tag] = true
			}
		}
	}
	return shared
}
