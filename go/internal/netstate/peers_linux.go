package netstate

import (
	"context"
	"errors"
	"os"
)

// EstablishedTCPPeers counts established TCP sockets by remote ip:port.
// Big-endian kernels print addresses differently, so their counts stay zero.
func EstablishedTCPPeers(context.Context) (map[string]int, error) {
	peers := make(map[string]int)
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		file, err := os.Open(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		err = errors.Join(parseProcTCP(file, peers), file.Close())
		if err != nil {
			return nil, err
		}
	}
	return peers, nil
}
