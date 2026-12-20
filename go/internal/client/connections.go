//go:build linux || windows

package client

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/netstate"
)

// EndpointConnections compares the configured transport pool of an endpoint
// with the TCP connections that exist right now.
type EndpointConnections struct {
	Tag            string
	Address        string
	Port           int
	Transport      string
	MaxConnections int
	Established    int
}

// ListConnections reads Live endpoints and counts established TCP sockets.
func ListConnections(ctx context.Context) ([]EndpointConnections, error) {
	liveDir, err := config.LiveRoleDir("client")
	if err != nil {
		return nil, err
	}
	meta, err := loadLiveRuntimeMeta(liveDir)
	if err != nil {
		return nil, err
	}
	peers, err := netstate.EstablishedTCPPeers(ctx)
	if err != nil {
		return nil, err
	}
	var result []EndpointConnections
	for _, ep := range runtimeDesiredToClientInstallState(meta.Desired).Endpoints {
		if ep.Disabled {
			continue
		}
		address := strings.TrimSpace(ep.Address)
		if address == "" {
			address = strings.TrimSpace(ep.Hostname)
		}
		item := EndpointConnections{Tag: ep.Tag, Address: address, Port: ep.Port, Transport: ep.Transport}
		if item.Transport == "" {
			item.Transport = "tcp"
		}
		if ep.XHTTP != nil {
			item.MaxConnections = int(ep.XHTTP.MaxConnections)
		}
		item.Established = countPeers(ctx, peers, address, ep.Port)
		result = append(result, item)
	}
	return result, nil
}

func countPeers(ctx context.Context, peers map[string]int, host string, port int) int {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		addresses = []string{host}
	}
	total := 0
	for _, address := range addresses {
		total += peers[net.JoinHostPort(address, strconv.Itoa(port))]
	}
	return total
}
