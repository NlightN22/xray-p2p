package ping

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/pingwire"
)

func pingUDP(ctx context.Context, addr string, timeout time.Duration, proxyAddr string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	nonce, err := newNonce()
	if err != nil {
		return 0, err
	}
	request := []byte(pingwire.RequestPrefix + (nonce + "00000000000000000000")[:pingwire.NonceSize])
	want, _ := pingwire.Reply(request)

	var header []byte
	relay := addr
	if proxyAddr != "" {
		control, bound, err := socksUDPAssociate(ctx, proxyAddr)
		if err != nil {
			return 0, err
		}
		defer control.Close()
		relay = bound
		if header, err = socksUDPHeader(addr); err != nil {
			return 0, err
		}
	}
	remote, err := net.ResolveUDPAddr("udp", relay)
	if err != nil {
		return 0, err
	}
	// The socket stays unconnected: a multi-address peer or a relay may answer
	// from another address, and the random nonce identifies the reply.
	conn, err := net.ListenUDP("udp", nil)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, err
	}
	start := time.Now()
	if _, err := conn.WriteToUDP(append(header, request...), remote); err != nil {
		return 0, err
	}
	buf := make([]byte, 2048)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			return 0, err
		}
		if bytes.HasSuffix(buf[:n], want) {
			return time.Since(start), nil
		}
	}
}

// socksUDPAssociate keeps the control connection open for the relay lifetime.
func socksUDPAssociate(ctx context.Context, proxyAddr string) (net.Conn, string, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, "", fmt.Errorf("dial SOCKS5 proxy: %w", err)
	}
	relay, err := negotiateUDP(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, "", err
	}
	host, port, err := net.SplitHostPort(relay)
	if ip := net.ParseIP(host); err == nil && ip != nil && ip.IsUnspecified() {
		proxyHost, _, _ := net.SplitHostPort(proxyAddr)
		relay = net.JoinHostPort(proxyHost, port)
	}
	return conn, relay, nil
}

func negotiateUDP(ctx context.Context, conn net.Conn) (string, error) {
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return "", err
		}
	}
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		return "", err
	}
	method := make([]byte, 2)
	if _, err := io.ReadFull(conn, method); err != nil || method[0] != 5 || method[1] != 0 {
		return "", errors.New("SOCKS5 proxy rejected the handshake")
	}
	if _, err := conn.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return "", err
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil || head[1] != 0 {
		return "", errors.New("SOCKS5 proxy refused UDP ASSOCIATE")
	}
	var size int
	switch head[3] {
	case 1:
		size = net.IPv4len
	case 4:
		size = net.IPv6len
	default:
		return "", errors.New("SOCKS5 proxy returned an unsupported relay address")
	}
	rest := make([]byte, size+2)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return "", err
	}
	port := binary.BigEndian.Uint16(rest[size:])
	return net.JoinHostPort(net.IP(rest[:size]).String(), strconv.Itoa(int(port))), nil
}

func socksUDPHeader(addr string) ([]byte, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("invalid port %q", portText)
	}
	header := []byte{0, 0, 0}
	if ip4 := net.ParseIP(host).To4(); ip4 != nil {
		header = append(append(header, 1), ip4...)
	} else if ip := net.ParseIP(host); ip != nil {
		header = append(append(header, 4), ip.To16()...)
	} else if len(host) > 0 && len(host) < 256 {
		header = append(append(header, 3, byte(len(host))), host...)
	} else {
		return nil, fmt.Errorf("invalid host %q", host)
	}
	return binary.BigEndian.AppendUint16(header, uint16(port)), nil
}
