//go:build xray_smoke

package xrayapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"testing"
	"time"
)

func smokeNativeReverse(t *testing.T, client *Client, certPath, keyPath string) {
	t.Helper()
	if !client.geodataRouting {
		return
	}
	ctx := context.Background()
	localPort, publicPort := freeTCPPort(t), freeTCPPort(t)
	const id = "550e8400-e29b-41d4-a716-446655440000"
	registration := map[string]any{
		"tag": "reverse-registration", "protocol": "vless", "listen": "127.0.0.1", "port": localPort,
		"settings": map[string]any{"decryption": "none", "clients": []any{map[string]any{
			"id": id, "email": "reverse-smoke", "reverse": map[string]any{"tag": "native-portal-smoke"},
		}}}, "streamSettings": map[string]any{"network": "tcp", "security": "none"},
	}
	if err := client.AddInbound(ctx, mustInbound(t, registration)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.RemoveInbound(ctx, "reverse-registration"); err != nil {
			t.Error(err)
		}
	}()
	public := smokeTrojanInbound("native-public-smoke", publicPort, certPath, keyPath)
	public["settings"].(map[string]any)["fallbacks"] = []any{map[string]any{"dest": fmt.Sprintf("127.0.0.1:%d", localPort)}}
	if err := client.AddInbound(ctx, mustInbound(t, public)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.RemoveInbound(ctx, "native-public-smoke"); err != nil {
			t.Error(err)
		}
	}()
	certificate, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(certificate)
	if block == nil {
		t.Fatal("invalid test certificate")
	}
	pin := sha256.Sum256(block.Bytes)
	outbound := map[string]any{
		"tag": "native-register-smoke", "protocol": "vless",
		"settings": map[string]any{"address": "127.0.0.1", "port": publicPort, "id": id, "encryption": "none",
			"reverse": map[string]any{"tag": "native-bridge-smoke"}},
		"streamSettings": map[string]any{"network": "tcp", "security": "tls", "tlsSettings": map[string]any{
			"pinnedPeerCertSha256": hex.EncodeToString(pin[:]),
		}},
	}
	if err := client.AddOutbound(ctx, mustOutbound(t, outbound)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.RemoveOutbound(ctx, "native-register-smoke"); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(8 * time.Second)
	for {
		tags, err := client.ListOutboundTags(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if contains(tags, "native-portal-smoke") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native reverse did not authenticate through the existing Trojan TLS listener")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := client.VerifyOutboundTransport(ctx, map[string]map[string]any{"native-register-smoke": outbound}); err != nil {
		t.Fatal(err)
	}
	smokeNativeReverseTraffic(t, client)
}
