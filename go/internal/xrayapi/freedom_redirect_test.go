package xrayapi

import "testing"

func TestFreedomRedirectKeepsTheOverride(t *testing.T) {
	config, err := freedomProxySettings(map[string]any{"settings": map[string]any{"redirect": "127.0.0.1:0"}})
	if err != nil {
		t.Fatal(err)
	}
	server := config.GetDestinationOverride().GetServer()
	if string(server.GetAddress().GetIp()) == "" || server.GetPort() != 0 {
		t.Fatalf("override = %v", server)
	}
	if _, err := freedomRedirect("nonsense"); err == nil {
		t.Fatal("expected an invalid redirect to be refused")
	}
}
