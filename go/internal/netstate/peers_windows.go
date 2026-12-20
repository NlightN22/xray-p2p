package netstate

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
)

// EstablishedTCPPeers counts established TCP sockets by remote ip:port.
func EstablishedTCPPeers(ctx context.Context) (map[string]int, error) {
	peers := make(map[string]int)
	for _, family := range []string{"tcp", "tcpv6"} {
		output, err := exec.CommandContext(ctx, "netstat", "-n", "-p", family).Output()
		if err != nil {
			return nil, fmt.Errorf("list TCP connections: %w", err)
		}
		if err := parseNetstat(bytes.NewReader(output), peers); err != nil {
			return nil, err
		}
	}
	return peers, nil
}
