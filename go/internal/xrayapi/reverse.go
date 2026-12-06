package xrayapi

import (
	"errors"

	"google.golang.org/protobuf/encoding/protowire"
)

func appendVLESSReverse(account []byte, raw any) ([]byte, error) {
	if raw == nil {
		return account, nil
	}
	reverse, ok := raw.(map[string]any)
	if !ok || len(reverse) != 1 || stringFromAny(reverse["tag"]) == "" {
		return nil, errors.New("VLESS reverse requires exactly a nonempty tag")
	}
	value := protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), stringFromAny(reverse["tag"]))
	return protowire.AppendBytes(protowire.AppendTag(account, 7, protowire.BytesType), value), nil
}
