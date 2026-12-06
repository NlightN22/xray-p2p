package server

import (
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/extensions"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
)

func TestNativeReverseUsesExistingTLSListener(t *testing.T) {
	cfg := xrayconfig.DefaultServerConfig()
	desired := desiredServerConfig{Users: []trojanClient{{Email: "user", Password: "secret", PreviousCredentialForRotation: "previous", RotationExpiresAt: time.Now().Add(time.Hour)}},
		Reverse: serverReverseState{"active": {Tag: "active", Domain: "shared-registration.example", UserID: "user"}, "disabled": {Tag: "disabled", UserID: "user", Disabled: true}}}
	inbound := buildTrojanInbound(cfg, 443, "cert.pem", "key.pem", false, desired.Users)
	doc := map[string]any{"inbounds": []any{inbound}, "reverse": map[string]any{"portals": []any{
		map[string]any{"tag": "active", "domain": "shared-registration.example"}, map[string]any{"tag": "disabled", "domain": "disabled"},
	}}, "routing": map[string]any{"rules": []any{}}}
	if err := buildNativeReverse(doc, desired, cfg); err != nil {
		t.Fatal(err)
	}
	if err := extensions.ApplyVLESSReverse(doc, "portals", map[string]bool{"active": true}); err != nil {
		t.Fatal(err)
	}
	inbounds := doc["inbounds"].([]any)
	if len(inbounds) != 2 || inbound["protocol"] != "trojan" || inbound["port"] != 443 || doc["reverse"] != nil {
		t.Fatal("migration changed the public tunnel or retained legacy reverse")
	}
	registration := inbounds[1].(map[string]any)
	accounts := registration["settings"].(map[string]any)["clients"].([]any)
	if len(accounts) != 2 || registration["listen"] != "127.0.0.1" {
		t.Fatal("rotation overlap was lost or reverse listener became public")
	}
	for i, secret := range []string{"secret", "previous"} {
		id, _ := identity.ReverseCredential(secret, "shared-registration.example")
		account := accounts[i].(map[string]any)
		if account["id"] != id || account["reverse"].(map[string]any)["tag"] != "active" {
			t.Fatal("rotation credentials lost their authenticated channel binding")
		}
	}
	if _, err := xrayapi.InboundFromMap(registration); err != nil {
		t.Fatalf("runtime registration: %v", err)
	}
	blocked := doc["outbounds"].([]any)
	if len(blocked) != 1 || blocked[0].(map[string]any)["tag"] != "disabled" || blocked[0].(map[string]any)["protocol"] != "blackhole" {
		t.Fatal("disabled channel must remain a closed routing target")
	}
}
