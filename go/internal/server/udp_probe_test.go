package server

import (
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/pingwire"
)

func TestUDPProbeRepliesFromProbedAddressAndCloses(t *testing.T) {
	reserved, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(reserved.LocalAddr().String())
	_ = reserved.Close()
	probe := startUDPProbe(":" + port)
	host := "127.0.0.1"
	if runtime.GOOS == "linux" {
		host = "127.255.0.1"
	}
	// A connected socket rejects a reply that comes from another address.
	conn, err := net.Dial("udp4", net.JoinHostPort(host, port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(pingwire.RequestPrefix + "01234567890123456789")); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := net.ListenPacket("udp4", ":"+port)
	if err != nil {
		t.Fatalf("port still bound: %v", err)
	}
	_ = again.Close()
}
