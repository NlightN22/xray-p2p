// Package netstate reads OS socket state.
package netstate

import (
	"bufio"
	"encoding/binary"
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
		// The kernel prints every 32-bit word of the address in host order.
		for i := 0; i < len(raw); i += 4 {
			binary.NativeEndian.PutUint32(raw[i:], binary.BigEndian.Uint32(raw[i:]))
		}
		peers[net.JoinHostPort(net.IP(raw).String(), strconv.Itoa(int(number)))]++
	}
	return scanner.Err()
}
