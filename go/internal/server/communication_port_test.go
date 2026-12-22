package server

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func occupyPort(t *testing.T) (net.Listener, int) {
	t.Helper()
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	return ln, ln.Addr().(*net.TCPAddr).Port
}

// unusedPort returns a port free over both TCP and UDP; a port the system
// hands out for TCP can still be bound over UDP on Windows.
func unusedPort(t *testing.T) int {
	t.Helper()
	for range 100 {
		ln, port := occupyPort(t)
		udp, err := net.ListenPacket("udp", ":"+strconv.Itoa(port))
		_ = ln.Close()
		if err == nil {
			_ = udp.Close()
			return port
		}
	}
	t.Fatal("no port is free over both TCP and UDP")
	return 0
}

func TestCommunicationPortSkipsBoundAndReservedPorts(t *testing.T) {
	busy, busyPort := occupyPort(t)
	defer busy.Close()
	freePort := unusedPort(t)

	proposals := []int{busyPort, freePort}
	got, err := pickCommunicationPort(func(...int) (int, error) {
		if len(proposals) == 0 {
			return 0, errors.New("the free port was not accepted")
		}
		next := proposals[0]
		proposals = proposals[1:]
		return next, nil
	}, nil)
	if err != nil || got != freePort {
		t.Fatalf("got %d, %v; want %d", got, err, freePort)
	}

	reserved := reservedCommunicationPorts(config.ServerConfig{TrojanPort: "31443"})
	for _, port := range []int{31443, 58443, 62022, 62023, 62024, 62025, 48044, 48054, 51080, 51180} {
		if !slices.Contains(reserved, port) {
			t.Fatalf("port %d is not reserved: %v", port, reserved)
		}
	}
}

func TestPortListenerRetriesWhenNothingOpensAtStart(t *testing.T) {
	busy, port := occupyPort(t)
	rt := controlplane.Runtime{}
	rt.Endpoint.Port = port
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ln := listenRuntimePorts(ctx, "1", func() (controlplane.Runtime, error) { return rt, nil })
	defer ln.Close()
	_ = busy.Close()

	go func() {
		for ctx.Err() == nil {
			conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
			if err == nil {
				_ = conn.Close()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	timeout := time.AfterFunc(5*communicationPortsRefresh, func() { _ = ln.Close() })
	defer timeout.Stop()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatalf("listener never opened the freed port: %v", err)
	}
	_ = conn.Close()
}

func TestPlanCommunicationRejectsBusyPortBeforeWriting(t *testing.T) {
	load := communicationTestConfig(t)
	busy, port := occupyPort(t)
	defer busy.Close()
	_, err := PlanCommunication(load(), CommunicationRequest{Port: strconv.Itoa(port)}, false)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("busy port accepted: %v", err)
	}
	udp, err := net.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	udpPort := udp.LocalAddr().(*net.UDPAddr).Port
	if _, err := PlanCommunication(load(), CommunicationRequest{Port: strconv.Itoa(udpPort)}, false); err == nil {
		t.Fatal("port busy over UDP accepted")
	}
	if _, err := os.Stat(config.ConfigPath("xp2p-server.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("planning wrote settings: %v", err)
	}
	planned, err := PlanCommunication(load(), CommunicationRequest{}, false)
	if err != nil || planned.Port == "62022" || planned.Path == "/" {
		t.Fatalf("new installation plan: %+v, %v", planned, err)
	}
}

func TestPlanCommunicationAcceptsPortHeldByOwnServer(t *testing.T) {
	load := communicationTestConfig(t)
	certPath, keyPath := createTestCertificateFiles(t, t.TempDir(), "edge.example")
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	own, err := tls.Listen("tcp", ":0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	go func() {
		for {
			conn, err := own.Accept()
			if err != nil {
				return
			}
			_ = conn.(*tls.Conn).Handshake()
			_ = conn.Close()
		}
	}()
	cfg := load()
	cfg.Port = strconv.Itoa(own.Addr().(*net.TCPAddr).Port)
	cfg.CertificateFile = certPath
	explicit := CommunicationRequest{Port: cfg.Port}
	if _, err := PlanCommunication(cfg, explicit, true); err != nil {
		t.Fatalf("own port rejected: %v", err)
	}
	cfg.CertificateFile = keyPath
	if _, err := PlanCommunication(cfg, explicit, true); err == nil {
		t.Fatal("foreign listener accepted")
	}
	if _, err := PlanCommunication(cfg, CommunicationRequest{}, true); err != nil {
		t.Fatalf("kept port probed: %v", err)
	}
}

func TestChangeCommunicationRejectsBusyPort(t *testing.T) {
	load := communicationTestConfig(t)
	busy, port := occupyPort(t)
	defer busy.Close()
	_, err := ChangeCommunication(load(), CommunicationRequest{Port: strconv.Itoa(port)})
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("busy port accepted: %v", err)
	}
	if load().PreviousCommunicationPort != "" {
		t.Fatal("settings changed")
	}
}
