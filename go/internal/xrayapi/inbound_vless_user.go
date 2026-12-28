package xrayapi

import (
	"context"
	"fmt"

	commonprotocol "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonprotocol"
	handlercommand "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/handlercommand"
)

// AddVLESSInboundUser adds one client of a VLESS inbound, keeping its reverse tag.
func (c *Client) AddVLESSInboundUser(ctx context.Context, tag string, client map[string]any) error {
	account, err := vlessInboundAccount(client)
	if err != nil {
		return err
	}
	op, err := typedMessage(&handlercommand.AddUserOperation{
		User: &commonprotocol.User{Email: stringFromAny(client["email"]), Account: account},
	})
	if err != nil {
		return err
	}
	if _, err := c.handler.AlterInbound(ctx, &handlercommand.AlterInboundRequest{Tag: tag, Operation: op}); err != nil {
		return fmt.Errorf("add inbound user: %w", err)
	}
	return nil
}
