package clientcmd

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func TestDeployInstallOptionsKeepXHTTPProfile(t *testing.T) {
	link, err := parseTrojanLink("vless://550e8400-e29b-41d4-a716-446655440000@hub.example:443?encryption=none&security=tls&type=xhttp&path=%2Fcustom&mode=stream-one#alice")
	if err != nil {
		t.Fatal(err)
	}
	opts := buildInstallOptionsFromLink(config.Config{}, link)
	if opts.Profile != "vless-xhttp-tls" || opts.Transport != "xhttp" || opts.XHTTP == nil || opts.XHTTP.Path != "/custom" {
		t.Fatalf("deploy lost XHTTP profile: %#v", opts)
	}
}
