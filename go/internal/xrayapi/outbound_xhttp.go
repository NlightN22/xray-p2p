package xrayapi

import (
	"errors"
	"fmt"
	"math"

	commonserial "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonserial"
	internetconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/internetconfig"
	"google.golang.org/protobuf/encoding/protowire"
)

var xhttpStreamFields = map[string]struct{}{
	"network": {}, "security": {}, "tlsSettings": {}, "xhttpSettings": {},
}

var xhttpFields = map[string]struct{}{
	"host": {}, "path": {}, "mode": {}, "xmux": {},
}

func vlessStreamSettings(outbound map[string]any) (*internetconfig.StreamConfig, error) {
	stream, _ := outbound["streamSettings"].(map[string]any)
	if stream["network"] != "xhttp" {
		return trojanStreamSettings(outbound)
	}
	if err := rejectUnknownKeys(stream, xhttpStreamFields, "XHTTP streamSettings"); err != nil {
		return nil, err
	}
	if stream["security"] != "tls" {
		return nil, errors.New("XHTTP stream requires TLS")
	}
	settings, ok := stream["xhttpSettings"].(map[string]any)
	if !ok {
		return nil, errors.New("xhttpSettings are required")
	}
	if err := rejectUnknownKeys(settings, xhttpFields, "xhttpSettings"); err != nil {
		return nil, err
	}
	transport, err := xhttpTransportSettings(settings)
	if err != nil {
		return nil, err
	}
	tlsSettings, err := tlsClientSettings(stream["tlsSettings"])
	if err != nil {
		return nil, err
	}
	tlsMsg, err := typedMessage(tlsSettings)
	if err != nil {
		return nil, err
	}
	return &internetconfig.StreamConfig{
		ProtocolName: "splithttp",
		TransportSettings: []*internetconfig.TransportConfig{{
			ProtocolName: "splithttp",
			Settings:     transport,
		}},
		SecurityType:     tlsMsg.Type,
		SecuritySettings: []*commonserial.TypedMessage{tlsMsg},
	}, nil
}

func xhttpTransportSettings(settings map[string]any) (*commonserial.TypedMessage, error) {
	return encodeXHTTPTransport(settings, true)
}

func encodeXHTTPTransport(settings map[string]any, requireXMUX bool) (*commonserial.TypedMessage, error) {
	path := stringFromAny(settings["path"])
	if path == "" {
		return nil, errors.New("XHTTP path is required")
	}
	mode := stringFromAny(settings["mode"])
	switch mode {
	case "stream-one", "stream-up", "packet-up", "auto":
	default:
		return nil, fmt.Errorf("unsupported XHTTP mode %q", mode)
	}
	// Match Xray 26.2.6's SplitHTTPConfig.Build and splithttp/config.proto.
	fields, ok := settings["xmux"].(map[string]any)
	if requireXMUX && (!ok || len(fields) != 3) {
		return nil, errors.New("XHTTP xmux requires connection, request and lifetime limits")
	}
	var xmux []byte
	if requireXMUX {
		for _, field := range []struct {
			name   string
			number protowire.Number
		}{
			{"maxConnections", 2}, {"hMaxRequestTimes", 4}, {"hMaxReusableSecs", 5},
		} {
			n, ok := fields[field.name].(float64)
			if !ok || n < 1 || n > math.MaxInt32 || math.Trunc(n) != n {
				return nil, fmt.Errorf("XHTTP %s must be a positive int32", field.name)
			}
			xmux = appendXHTTPRange(xmux, field.number, uint64(n), uint64(n))
		}

	}
	var data []byte
	if host := stringFromAny(settings["host"]); host != "" {
		data = protowire.AppendString(protowire.AppendTag(data, 1, protowire.BytesType), host)
	}
	data = protowire.AppendString(protowire.AppendTag(data, 2, protowire.BytesType), path)
	data = protowire.AppendString(protowire.AppendTag(data, 3, protowire.BytesType), mode)
	if requireXMUX {
		data = protowire.AppendBytes(protowire.AppendTag(data, 12, protowire.BytesType), xmux)
	}
	for _, field := range []struct {
		number protowire.Number
		value  string
	}{
		{15, "x_padding"}, {16, "X-Padding"}, {17, "queryInHeader"}, {18, "repeat-x"},
		{19, "POST"}, {20, "path"}, {22, "path"}, {24, "body"},
	} {
		data = protowire.AppendString(protowire.AppendTag(data, field.number, protowire.BytesType), field.value)
	}
	return &commonserial.TypedMessage{Type: "xray.transport.internet.splithttp.Config", Value: data}, nil
}

func appendXHTTPRange(data []byte, field protowire.Number, from, to uint64) []byte {
	value := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), from)
	value = protowire.AppendVarint(protowire.AppendTag(value, 2, protowire.VarintType), to)
	return protowire.AppendBytes(protowire.AppendTag(data, field, protowire.BytesType), value)
}
