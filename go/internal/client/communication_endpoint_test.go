//go:build windows || linux

package client

import (
	"context"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

func TestStageEndpointKeepsCommunicationSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)
	t.Setenv("XP2P_LOG_ROOT", dir)
	err := StageEndpoint(context.Background(), InstallOptions{
		InstallDir: dir, ServerAddress: "127.0.0.1", ServerPort: "58443",
		User: "alice", Password: "secret", ServerName: "hub.example",
		CommunicationPort: 31000, CommunicationPath: "/hidden",
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := loadClientInstallState(config.ConfigPath(layout.ClientConfigFileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := state.Endpoints[0]; got.CommunicationPort != 31000 || got.CommunicationPath != "/hidden" {
		t.Fatalf("settings lost: %+v", got)
	}
}
