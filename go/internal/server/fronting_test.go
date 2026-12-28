package server

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func TestPublicTunnelPortDefaultsToListenerPort(t *testing.T) {
	cfg := config.ServerConfig{TrojanPort: "58443"}
	if got := publicTunnelPort(cfg); got != 58443 {
		t.Fatalf("port = %d", got)
	}
	cfg.PublicPort = "443"
	if got := publicTunnelPort(cfg); got != 443 {
		t.Fatalf("port = %d", got)
	}
}

func TestPublicPortIsReserved(t *testing.T) {
	cfg := config.ServerConfig{TrojanPort: "58443", PublicPort: "443"}
	if !usedByTunnel(cfg, 443) || !usedByTunnel(cfg, 58443) || usedByTunnel(cfg, 8443) {
		t.Fatal("tunnel ports not recognized")
	}
}

func TestValidateFronting(t *testing.T) {
	if err := validateFronting(config.ServerConfig{Listen: "127.0.0.1", PublicPort: "443"}); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []config.ServerConfig{{Listen: "localhost:1"}, {PublicPort: "0"}, {PublicPort: "https"}} {
		if validateFronting(cfg) == nil {
			t.Fatalf("accepted %+v", cfg)
		}
	}
}
