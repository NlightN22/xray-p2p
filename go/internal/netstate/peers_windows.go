package netstate

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	tcpTableOwnerPIDConnections = 4
	tcpStateEstablished         = 5
)

// EstablishedTCPPeers counts established TCP sockets by remote ip:port.
// It reads the IP Helper table: netstat state names depend on the OS language.
func EstablishedTCPPeers(context.Context) (map[string]int, error) {
	peers := make(map[string]int)
	// Row layouts of MIB_TCPROW_OWNER_PID and MIB_TCP6ROW_OWNER_PID.
	if err := addPeers(peers, windows.AF_INET, 24, 0, 12, 4, 16); err != nil {
		return nil, err
	}
	if err := addPeers(peers, windows.AF_INET6, 56, 48, 24, 16, 44); err != nil {
		return nil, err
	}
	return peers, nil
}

func addPeers(peers map[string]int, family, rowSize, stateAt, remoteAt, addressSize, portAt int) error {
	var size uint32
	var table []byte
	for attempt := 0; attempt < 5; attempt++ {
		var pointer uintptr
		if len(table) > 0 {
			pointer = uintptr(unsafe.Pointer(&table[0]))
		}
		code, _, _ := getExtendedTCPTable.Call(pointer, uintptr(unsafe.Pointer(&size)), 0,
			uintptr(family), tcpTableOwnerPIDConnections, 0)
		if windows.Errno(code) == windows.ERROR_INSUFFICIENT_BUFFER {
			table = make([]byte, size+1024)
			size = uint32(len(table))
			continue
		}
		if code != 0 {
			return fmt.Errorf("list TCP connections: %w", windows.Errno(code))
		}
		if len(table) < 4 {
			return nil
		}
		count := int(binary.LittleEndian.Uint32(table))
		for i := 0; i < count && 4+(i+1)*rowSize <= len(table); i++ {
			row := table[4+i*rowSize:]
			if binary.LittleEndian.Uint32(row[stateAt:]) != tcpStateEstablished {
				continue
			}
			ip := net.IP(row[remoteAt : remoteAt+addressSize])
			port := binary.BigEndian.Uint16(row[portAt:])
			peers[net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))]++
		}
		return nil
	}
	return fmt.Errorf("list TCP connections: table keeps growing")
}
