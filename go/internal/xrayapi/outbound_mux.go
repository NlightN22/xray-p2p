package xrayapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	handlercommand "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/handlercommand"
	proxymanconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/proxymanconfig"
	"google.golang.org/protobuf/proto"
)

var outboundMuxFields = map[string]struct{}{
	"enabled":         {},
	"concurrency":     {},
	"xudpConcurrency": {},
	"xudpProxyUDP443": {},
}

func outboundMultiplexSettings(outbound map[string]any) (*proxymanconfig.MultiplexingConfig, error) {
	raw, exists := outbound["mux"]
	if !exists {
		return nil, nil
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("outbound mux must be an object")
	}
	if err := rejectUnknownKeys(fields, outboundMuxFields, "mux"); err != nil {
		return nil, err
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("encode outbound mux: %w", err)
	}
	var mux struct {
		Enabled         bool
		Concurrency     int16
		XudpConcurrency int16
		XudpProxyUDP443 string
	}
	if err := json.Unmarshal(data, &mux); err != nil {
		return nil, fmt.Errorf("decode outbound mux: %w", err)
	}
	switch mux.XudpProxyUDP443 {
	case "":
		mux.XudpProxyUDP443 = "reject"
	case "reject", "allow", "skip":
	default:
		return nil, fmt.Errorf("unsupported mux xudpProxyUDP443 %q", mux.XudpProxyUDP443)
	}
	return &proxymanconfig.MultiplexingConfig{
		Enabled:         mux.Enabled,
		Concurrency:     int32(mux.Concurrency),
		XudpConcurrency: int32(mux.XudpConcurrency),
		XudpProxyUDP443: mux.XudpProxyUDP443,
	}, nil
}

func (c *Client) VerifyOutboundTransport(ctx context.Context, expected map[string]map[string]any) error {
	if len(expected) == 0 {
		return nil
	}
	response, err := c.handler.ListOutbounds(ctx, &handlercommand.ListOutboundsRequest{})
	if err != nil {
		return fmt.Errorf("list outbound transport settings: %w", err)
	}
	verified := 0
	for _, outbound := range response.GetOutbounds() {
		tag := outbound.GetTag()
		desired, ok := expected[tag]
		if !ok {
			continue
		}
		want, err := outboundMultiplexSettings(desired)
		if err != nil {
			return err
		}
		if want.GetEnabled() && want.GetConcurrency() == 0 {
			want.Concurrency = 8
		}
		var sender proxymanconfig.SenderConfig
		if err := proto.Unmarshal(outbound.GetSenderSettings().GetValue(), &sender); err != nil {
			return fmt.Errorf("decode sender settings for %s: %w", tag, err)
		}
		if stream, _ := desired["streamSettings"].(map[string]any); stream["network"] == "xhttp" {
			wantStream, err := vlessStreamSettings(desired)
			if err != nil {
				return err
			}
			if !proto.Equal(sender.GetStreamSettings(), wantStream) {
				return fmt.Errorf("outbound %s XHTTP settings differ from candidate", tag)
			}
		}
		if !proto.Equal(sender.GetMultiplexSettings(), want) {
			return fmt.Errorf("outbound %s mux settings differ from candidate", tag)
		}
		verified++
	}
	if verified != len(expected) {
		return errors.New("outbounds missing from transport verification")
	}
	return nil
}
