package client

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

func TestNormalizeInstallProfileKeepsXHTTPSettings(t *testing.T) {
	opts := InstallOptions{Profile: string(tunnel.ProfileVLESSXHTTPTLS), Password: "550e8400-e29b-41d4-a716-446655440000"}
	profile, err := normalizeInstallProfile(opts)
	if err != nil || profile.XHTTP == nil || profile.XHTTP.Path != "/xp2p" || profile.XHTTP.MaxConnections != 1 {
		t.Fatalf("default XHTTP settings: %#v, %v", profile.XHTTP, err)
	}
	opts.XHTTP = &tunnel.XHTTPConfig{Path: "/custom", Mode: "stream-one", Host: "front.example"}
	profile, err = normalizeInstallProfile(opts)
	if err != nil || profile.XHTTP.Path != "/custom" || profile.XHTTP.Host != "front.example" {
		t.Fatalf("link XHTTP settings: %#v, %v", profile.XHTTP, err)
	}
	opts.Password = "not-a-uuid"
	if _, err := normalizeInstallProfile(opts); err == nil {
		t.Fatal("accepted non-UUID credential")
	}
}
