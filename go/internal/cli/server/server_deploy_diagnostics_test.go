package servercmd

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// A new installation draws its port after the deploy listener is configured.
func TestDeployDiagnosticsFollowsRuntimePortUnlessPinned(t *testing.T) {
	cfg := config.Config{Server: config.ServerConfig{Port: "62022"}}

	if opts := (&deployServer{Cfg: cfg}).diagnosticsOptions("live"); !opts.FollowRuntime {
		t.Fatal("control endpoint must follow the runtime port")
	}
	if opts := (&deployServer{Cfg: cfg, PinDiagPort: true}).diagnosticsOptions("live"); opts.FollowRuntime || opts.Port != "62022" {
		t.Fatalf("pinned port ignored: %+v", opts)
	}
}
