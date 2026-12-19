package xrayapi

import (
	"errors"

	commonserial "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonserial"
	internetconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/internetconfig"
)

func xhttpInboundStreamSettings(stream map[string]any) (*internetconfig.StreamConfig, error) {
	if err := rejectUnknownKeys(stream, xhttpStreamFields, "inbound XHTTP streamSettings"); err != nil {
		return nil, err
	}
	if stream["security"] != "tls" {
		return nil, errors.New("inbound XHTTP requires TLS")
	}
	settings, ok := stream["xhttpSettings"].(map[string]any)
	if !ok {
		return nil, errors.New("inbound xhttpSettings are required")
	}
	if err := rejectUnknownKeys(settings, map[string]struct{}{"path": {}, "mode": {}, "host": {}}, "inbound xhttpSettings"); err != nil {
		return nil, err
	}
	transport, err := encodeXHTTPTransport(settings, false)
	if err != nil {
		return nil, err
	}
	rawTLS, ok := stream["tlsSettings"].(map[string]any)
	if !ok {
		return nil, errors.New("inbound TLS settings are required")
	}
	if err := rejectUnknownKeys(rawTLS, map[string]struct{}{"alpn": {}, "certificates": {}}, "inbound XHTTP TLS"); err != nil {
		return nil, err
	}
	alpn, ok := rawTLS["alpn"].([]any)
	if !ok || len(alpn) != 1 || alpn[0] != "h2" {
		return nil, errors.New("inbound XHTTP requires h2 ALPN")
	}
	tls, err := tlsServerSettings(map[string]any{"certificates": rawTLS["certificates"]})
	if err != nil {
		return nil, err
	}
	tls.NextProtocol = []string{"h2"}
	tlsMessage, err := typedMessage(tls)
	if err != nil {
		return nil, err
	}
	return &internetconfig.StreamConfig{ProtocolName: "splithttp",
		TransportSettings: []*internetconfig.TransportConfig{{ProtocolName: "splithttp", Settings: transport}},
		SecurityType:      tlsMessage.Type, SecuritySettings: []*commonserial.TypedMessage{tlsMessage}}, nil
}
