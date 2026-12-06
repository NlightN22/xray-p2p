//go:build xray_smoke

package xrayapi

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/proxy"
)

func smokeNativeReverseTraffic(t *testing.T, client *Client) {
	t.Helper()
	ctx := context.Background()
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err == nil {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			_, _ = io.Copy(conn, conn)
		}
	}()
	defer func() { _ = listener.Close(); <-done }()
	target := listener.Addr().(*net.TCPAddr)
	target.IP = net.ParseIP("127.0.0.1")
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
			target.IP = network.IP
			break
		}
	}
	outbound := map[string]any{"tag": "native-egress-smoke", "protocol": "freedom", "settings": map[string]any{
		"finalRules": []any{map[string]any{"action": "allow", "ip": []string{"0.0.0.0/0", "::/0"}}},
	}}
	if err := client.AddOutbound(ctx, mustOutbound(t, outbound)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.RemoveOutbound(ctx, "native-egress-smoke") }()
	socksPort := freeTCPPort(t)
	if err := client.AddInbound(ctx, mustInbound(t, map[string]any{
		"tag": "native-socks-smoke", "protocol": "socks", "listen": "127.0.0.1", "port": socksPort, "settings": map[string]any{},
	})); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.RemoveInbound(ctx, "native-socks-smoke") }()
	for _, rule := range []map[string]any{
		{"type": "field", "ruleTag": "native-egress-rule", "inboundTag": []string{"native-bridge-smoke"}, "outboundTag": "native-egress-smoke"},
		{"type": "field", "ruleTag": "native-portal-rule", "inboundTag": []string{"native-socks-smoke"}, "outboundTag": "native-portal-smoke"},
	} {
		if err := client.AddRule(ctx, rule); err != nil {
			t.Fatal(err)
		}
		tag := rule["ruleTag"].(string)
		defer func() { _ = client.RemoveRule(ctx, tag) }()
	}
	dialer, err := proxy.SOCKS5("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort)), nil, &net.Dialer{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := dialer.(proxy.ContextDialer).DialContext(dialCtx, "tcp", target.String())
	if err != nil {
		t.Fatalf("native reverse SOCKS egress: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	payload := []byte("native reverse LAN egress")
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	answer := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, answer); err != nil || string(answer) != string(payload) {
		t.Fatalf("native reverse echo: %q, %v", answer, err)
	}
}
