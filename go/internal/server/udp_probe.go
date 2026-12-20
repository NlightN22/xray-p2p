package server

import (
	"context"
	"net"

	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/pingwire"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

// startUDPProbe answers UDP diagnostics on the control port until ctx ends.
// A failure only disables the probe: the control service does not depend on it.
func startUDPProbe(ctx context.Context, listenAddr string) {
	conn, err := net.ListenPacket("udp", listenAddr)
	if err != nil {
		logging.Warn("UDP diagnostics disabled", "address", listenAddr, "err", err)
		return
	}
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			if reply, ok := pingwire.Reply(buf[:n]); ok {
				_, _ = conn.WriteTo(reply, addr)
			}
		}
	}()
}
