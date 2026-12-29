package server

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/xrayrule"
)

const controlOutboundTag = "xp2p-control"

// The outbound replaces every destination with this host and keeps the port.
// With a resolving domainStrategy the rule can match a spoofed name, which must
// still never leave the hub.
const controlRedirect = "127.0.0.1:0"

// applyControlRoute puts the control channel of tunnel users ahead of every
// other routing rule, so no user, domain or geo rule can capture a heartbeat.
func applyControlRoute(doc map[string]any, cfg config.ServerConfig, inboundTag string) error {
	current, err := CurrentCommunication(cfg)
	if err != nil {
		return err
	}
	ports := []string{strconv.Itoa(current.Port)}
	if raw := strings.TrimSpace(cfg.PreviousCommunicationPort); raw != "" {
		if port := strconv.Itoa(parsePortOrDefault(raw, current.Port)); !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	routing, ok := doc["routing"].(map[string]any)
	if !ok {
		return errors.New("routing section is missing")
	}
	outbounds := extractInterfaceSlice(doc["outbounds"])
	if _, taken := collectTags(outbounds)[controlOutboundTag]; taken {
		return errors.New("outbound tag " + controlOutboundTag + " is reserved")
	}
	doc["outbounds"] = append(outbounds, map[string]any{
		"protocol": "freedom", "tag": controlOutboundTag, "settings": map[string]any{"redirect": controlRedirect},
	})
	routing["rules"] = append([]any{map[string]any{
		"type":        "field",
		"ruleTag":     xrayrule.ControlChannel("server"),
		"inboundTag":  []string{inboundTag},
		"ip":          []string{"127.255.0.0/16"},
		"port":        strings.Join(ports, ","),
		"outboundTag": controlOutboundTag,
	}}, extractInterfaceSlice(routing["rules"])...)
	return nil
}
