package xrayapi

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

func TestTLSSystemTrustSurvivesRuntimeEncoding(t *testing.T) {
	settings, err := tlsClientSettings(map[string]any{"useSystemCA": true, "serverName": "hub.example"})
	if err != nil {
		t.Fatal(err)
	}
	want := protowire.AppendVarint(protowire.AppendTag(nil, 23, protowire.VarintType), 1)
	if !bytes.Equal(settings.ProtoReflect().GetUnknown(), want) || settings.AllowInsecure || settings.ServerName != "hub.example" {
		t.Fatal("runtime encoding lost system certificate trust or disabled TLS verification")
	}
	settings, err = tlsClientSettings(map[string]any{"useSystemCA": false})
	if err != nil || len(settings.ProtoReflect().GetUnknown()) != 0 {
		t.Fatal("explicit trust selection was not preserved")
	}
}
