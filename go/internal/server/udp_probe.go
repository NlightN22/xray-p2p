package server

import (
	"errors"
	"io"
	"net"
	"sync"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"

	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/pingwire"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

type udpProbe struct {
	conns []net.PacketConn
	wg    sync.WaitGroup
}

// startUDPProbe answers UDP diagnostics on the control port until closed.
// A failure only disables the probe: the control service does not depend on it.
func startUDPProbe(listenAddr string) io.Closer {
	probe := &udpProbe{}
	networks := []string{"udp"}
	if host, _, err := net.SplitHostPort(listenAddr); err == nil && host == "" {
		// Separate sockets let each family reply from the address that was probed.
		networks = []string{"udp4", "udp6"}
	}
	for _, network := range networks {
		conn, err := net.ListenPacket(network, listenAddr)
		if err != nil {
			logging.Warn("UDP diagnostics disabled", "network", network, "address", listenAddr, "err", err)
			continue
		}
		probe.conns = append(probe.conns, conn)
		probe.wg.Add(1)
		go probe.serve(network, conn)
	}
	return probe
}

func (p *udpProbe) Close() error {
	var result error
	for _, conn := range p.conns {
		result = errors.Join(result, conn.Close())
	}
	p.wg.Wait()
	return result
}

func (p *udpProbe) serve(network string, conn net.PacketConn) {
	defer p.wg.Done()
	exchange := udpExchange(network, conn)
	buf := make([]byte, 2048)
	for {
		if err := exchange(buf); errors.Is(err, net.ErrClosed) {
			return
		}
	}
}

// udpExchange answers one datagram. Where the platform reports the destination
// address, the reply uses it as the source so that multi-address hosts work.
func udpExchange(network string, conn net.PacketConn) func([]byte) error {
	switch network {
	case "udp4":
		packets := ipv4.NewPacketConn(conn)
		if packets.SetControlMessage(ipv4.FlagDst, true) == nil {
			return func(buf []byte) error {
				n, control, addr, err := packets.ReadFrom(buf)
				if reply, ok := pingwire.Reply(buf[:n]); err == nil && ok {
					var out *ipv4.ControlMessage
					if control != nil {
						out = &ipv4.ControlMessage{Src: control.Dst}
					}
					_, err = packets.WriteTo(reply, out, addr)
				}
				return err
			}
		}
	case "udp6":
		packets := ipv6.NewPacketConn(conn)
		if packets.SetControlMessage(ipv6.FlagDst, true) == nil {
			return func(buf []byte) error {
				n, control, addr, err := packets.ReadFrom(buf)
				if reply, ok := pingwire.Reply(buf[:n]); err == nil && ok {
					var out *ipv6.ControlMessage
					if control != nil {
						out = &ipv6.ControlMessage{Src: control.Dst}
					}
					_, err = packets.WriteTo(reply, out, addr)
				}
				return err
			}
		}
	}
	return func(buf []byte) error {
		n, addr, err := conn.ReadFrom(buf)
		if reply, ok := pingwire.Reply(buf[:n]); err == nil && ok {
			_, err = conn.WriteTo(reply, addr)
		}
		return err
	}
}
