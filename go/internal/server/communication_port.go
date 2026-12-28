package server

import (
	"errors"
	"net"
	"strconv"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
)

// deployListenPort is the default port of `server deploy`.
const deployListenPort = 62025

// reservedCommunicationPorts lists ports other xp2p components may open later.
func reservedCommunicationPorts(cfg config.ServerConfig) []int {
	client := xrayconfig.DefaultClientConfig().Inbounds
	server := xrayconfig.DefaultServerConfig().Inbounds
	return []int{
		parsePortOrDefault(cfg.SubscriptionPort, 0),
		DefaultTrojanPort,
		parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort),
		publicTunnelPort(cfg),
		tunnel.DefaultCommunicationPort,
		DiagnosticsMarkerPort,
		tunnel.DefaultCommunicationPort + 2,
		deployListenPort,
		client.Socks.Port, client.Dokodemo.Port,
		server.Socks.Port, server.Dokodemo.Port,
	}
}

func newCommunicationPort(cfg config.ServerConfig) (int, error) {
	return pickCommunicationPort(identity.NewCommunicationPort, reservedCommunicationPorts(cfg))
}

// pickCommunicationPort skips proposals that are already bound on this host.
func pickCommunicationPort(propose func(...int) (int, error), excluded []int) (int, error) {
	for range 100 {
		port, err := propose(excluded...)
		if err != nil {
			return 0, err
		}
		if communicationPortFree(port) {
			return port, nil
		}
		excluded = append(excluded, port)
	}
	return 0, errors.New("no free communication port found")
}

func communicationPortFree(port int) bool {
	address := ":" + strconv.Itoa(port)
	tcp, err := net.Listen("tcp", address)
	if err != nil {
		return false
	}
	defer tcp.Close()
	udp, err := net.ListenPacket("udp", address)
	if err != nil {
		return false
	}
	return udp.Close() == nil
}
