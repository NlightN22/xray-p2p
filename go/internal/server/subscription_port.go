//go:build windows || linux

package server

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
)

// PlanSubscriptionPort chooses the subscription port before anything changes.
// An existing installation keeps its value; zero means disabled.
func PlanSubscriptionPort(cfg config.ServerConfig, requested string, communication CommunicationRequest, installed bool) (int, error) {
	current := parsePortOrDefault(cfg.SubscriptionPort, 0)
	requested = strings.TrimSpace(requested)
	if requested == "" && (installed || current != 0) {
		return current, nil
	}
	taken := []int{
		parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort),
		publicTunnelPort(cfg),
		parsePortOrDefault(communication.Port, parsePortOrDefault(cfg.Port, 0)),
		parsePortOrDefault(cfg.PreviousCommunicationPort, 0),
	}
	if requested == "" {
		probe := cfg
		probe.SubscriptionPort = ""
		return pickCommunicationPort(identity.NewCommunicationPort, append(reservedCommunicationPorts(probe), taken...))
	}
	port, err := strconv.Atoi(requested)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid subscription port %q", requested)
	}
	for _, value := range taken {
		if port == value {
			return 0, fmt.Errorf("subscription port %d is already used by this server", port)
		}
	}
	// A port this server already serves cannot pass a bind probe.
	if port != current && !communicationPortFree(port) {
		return 0, fmt.Errorf("subscription port %d is busy", port)
	}
	return port, nil
}

// InitSubscriptionPort persists the port chosen by an install or deploy.
func InitSubscriptionPort(cfg config.ServerConfig, port int) error {
	if port == 0 || port == parsePortOrDefault(cfg.SubscriptionPort, 0) {
		return nil
	}
	doc, err := loadServerStateDoc(pendingConfigPath())
	if err != nil {
		return err
	}
	doc[serverSubscriptionPortKey] = strconv.Itoa(port)
	if err := writeServerStateDoc(pendingConfigPath(), doc); err != nil {
		return err
	}
	req, err := apply.NewRequest(apply.RoleServer)
	if err != nil {
		return err
	}
	return apply.WriteRequest(config.ApplyRequestPath(), req, config.AuditLogPath())
}
