//go:build xray_smoke

package xrayapi

import (
	"context"
	"testing"
)

func smokeXHTTPInbound(t *testing.T, client *Client, cert, key string) {
	t.Helper()
	port := freeTCPPort(t)
	inbound := smokeVLESSInbound("xhttp-inbound-smoke", port, cert, key)
	for _, raw := range inbound["settings"].(map[string]any)["clients"].([]any) {
		delete(raw.(map[string]any), "flow")
	}
	settings := inbound["streamSettings"].(map[string]any)
	delete(settings, "tcpSettings")
	settings["network"] = "xhttp"
	settings["xhttpSettings"] = map[string]any{"path": "/native-xhttp", "mode": "stream-one"}
	settings["tlsSettings"].(map[string]any)["alpn"] = []any{"h2"}
	if err := client.AddInbound(context.Background(), mustInbound(t, inbound)); err != nil {
		t.Fatalf("add managed XHTTP inbound through HandlerService: %v", err)
	}
	if err := client.RemoveInbound(context.Background(), "xhttp-inbound-smoke"); err != nil {
		t.Fatalf("remove managed XHTTP inbound: %v", err)
	}
}
