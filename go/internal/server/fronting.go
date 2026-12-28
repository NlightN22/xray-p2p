package server

import (
	"fmt"
	"net"
	"strconv"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// publicTunnelPort is the port clients connect to.
func publicTunnelPort(cfg config.ServerConfig) int {
	return parsePortOrDefault(cfg.PublicPort, parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort))
}

// usedByTunnel reports ports taken by the listener or by a fronting proxy.
func usedByTunnel(cfg config.ServerConfig, port int) bool {
	return port == parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort) || port == publicTunnelPort(cfg)
}

func validateFronting(cfg config.ServerConfig) error {
	if cfg.Listen != "" && net.ParseIP(cfg.Listen) == nil {
		return fmt.Errorf("server.listen must be an IP address: %q", cfg.Listen)
	}
	if cfg.PublicPort != "" {
		if port, err := strconv.Atoi(cfg.PublicPort); err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("server.public_port must be a port number: %q", cfg.PublicPort)
		}
	}
	return nil
}
