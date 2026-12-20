// Package netstate reads OS socket state.
package netstate

import (
	"bufio"
	"encoding/hex"
	"io"
	"net"
	"strconv"
	"strings"
)

// parseProcTCP adds established peers from a Linux /proc/net/tcp table.
func parseProcTCP(r io.Reader, peers map[string]int) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 || fields[3] != "01" {
			continue
		}
		address, port, ok := strings.Cut(fields[2], ":")
		raw, err := hex.DecodeString(address)
		number, portErr := strconv.ParseUint(port, 16, 16)
		if !ok || err != nil || portErr != nil || (len(raw) != net.IPv4len && len(raw) != net.IPv6len) {
			continue
		}
		// The kernel prints every 32-bit word in host (little-endian) order.
		for i := 0; i < len(raw); i += 4 {
			raw[i], raw[i+1], raw[i+2], raw[i+3] = raw[i+3], raw[i+2], raw[i+1], raw[i]
		}
		peers[net.JoinHostPort(net.IP(raw).String(), strconv.Itoa(int(number)))]++
	}
	return scanner.Err()
}

// parseNetstat adds established peers from Windows "netstat -n -p tcp" output.
func parseNetstat(r io.Reader, peers map[string]int) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 || !strings.EqualFold(fields[3], "ESTABLISHED") {
			continue
		}
		host, port, err := net.SplitHostPort(fields[2])
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); ip != nil {
			peers[net.JoinHostPort(ip.String(), port)]++
		}
	}
	return scanner.Err()
}
