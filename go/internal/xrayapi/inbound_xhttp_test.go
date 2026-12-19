package xrayapi

import (
	"testing"

	tlsconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/tlsconfig"
	"google.golang.org/protobuf/proto"
)

func TestInboundXHTTPPreservesTransportAndServerTLS(t *testing.T) {
	cert, key := testTLSPaths(t)
	inbound, err := InboundFromMap(map[string]any{
		"tag": "public", "listen": "0.0.0.0", "port": float64(443), "protocol": "vless",
		"settings": map[string]any{"decryption": "none", "clients": []any{map[string]any{"id": "550e8400-e29b-41d4-a716-446655440000", "email": "alice"}}},
		"streamSettings": map[string]any{"network": "xhttp", "security": "tls",
			"xhttpSettings": map[string]any{"path": "/custom", "host": "front.example", "mode": "stream-one"},
			"tlsSettings":   map[string]any{"alpn": []any{"h2"}, "certificates": []any{map[string]any{"certificateFile": cert, "keyFile": key}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	stream := decodeReceiver(t, inbound.ReceiverSettings).StreamSettings
	if stream.ProtocolName != "splithttp" || stream.TransportSettings[0].Settings.Type != "xray.transport.internet.splithttp.Config" {
		t.Fatalf("unexpected stream: %#v", stream)
	}
	tls := &tlsconfig.Config{}
	if err := proto.Unmarshal(stream.SecuritySettings[0].Value, tls); err != nil {
		t.Fatal(err)
	}
	if len(tls.NextProtocol) != 1 || tls.NextProtocol[0] != "h2" || tls.Certificate[0].CertificatePath != cert {
		t.Fatalf("server TLS lost: %#v", tls)
	}
}
