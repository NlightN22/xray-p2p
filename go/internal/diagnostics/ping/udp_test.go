package ping

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/pingwire"
)

func TestUDPPingAgainstResponder(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			if reply, ok := pingwire.Reply(buf[:n]); ok {
				_, _ = conn.WriteTo(reply, addr)
			}
		}
	}()
	if _, err := pingUDP(context.Background(), conn.LocalAddr().String(), time.Second, ""); err != nil {
		t.Fatal(err)
	}
}

func TestUDPReplyRejectsRepliesAndOtherSizes(t *testing.T) {
	request := []byte(pingwire.RequestPrefix + "01234567890123456789")
	reply, ok := pingwire.Reply(request)
	if !ok || len(reply) != len(request) {
		t.Fatalf("unexpected reply %q", reply)
	}
	for _, packet := range [][]byte{reply, append(request, 'x'), []byte(pingwire.RequestPrefix)} {
		if _, ok := pingwire.Reply(packet); ok {
			t.Fatalf("accepted %q", packet)
		}
	}
}
