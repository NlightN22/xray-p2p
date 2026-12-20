package netstate

import (
	"context"
	"net"
	"testing"
)

func TestEstablishedTCPPeersSeesLoopbackConnections(t *testing.T) {
	for _, address := range []string{"127.0.0.1:0", "[::1]:0"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		conn, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		peers, err := EstablishedTCPPeers(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if peers[listener.Addr().String()] != 1 {
			t.Fatalf("%s not counted in %v", listener.Addr(), peers)
		}
	}
}
