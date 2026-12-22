package server

import (
	"bytes"
	"crypto/tls"
	"encoding/pem"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// heldByOwnServer reports whether a configured port is served with this
// server's certificate, which holds for the service and a foreground run.
func heldByOwnServer(cfg config.ServerConfig, current Communication, port int) bool {
	if port != current.Port && strconv.Itoa(port) != strings.TrimSpace(cfg.PreviousCommunicationPort) {
		return false
	}
	certPath := strings.TrimSpace(cfg.CertificateFile)
	if certPath == "" {
		certPath = defaultCertPath()
	}
	data, err := os.ReadFile(certPath)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return false
	}
	// The peer certificate is compared byte by byte instead of being verified.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp",
		net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		return false
	}
	defer conn.Close()
	peers := conn.ConnectionState().PeerCertificates
	return len(peers) > 0 && bytes.Equal(peers[0].Raw, block.Bytes)
}
