//go:build windows || linux

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/service"
)

// The service restarts xray-core only when the apply request handler asks for it.
// A new port changes the control route, which reaches the running Xray via its API.
func TestCommunicationChangeAppliesWithoutRestart(t *testing.T) {
	load := communicationTestConfig(t)
	root := os.Getenv("XP2P_CONFIG_ROOT")
	certPath, keyPath := createTestCertificateFiles(t, root, "edge.example")
	desired := config.ConfigPath(layout.ServerConfigFileName)
	routing, apiListen := startFakeRoutingAPI(t)
	if err := os.WriteFile(desired, []byte("[server]\nhost = \"edge.example\"\ncertificate = \""+
		filepath.ToSlash(certPath)+"\"\nkey = \""+filepath.ToSlash(keyPath)+"\"\n"+
		"[server.xray.logs.api]\nlisten = \""+apiListen+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	extensionsDir, err := config.DesiredExtensionsDirForRole(apply.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := compileDesired(desired, extensionsDir)
	if err != nil {
		t.Fatal(err)
	}
	liveDir, err := config.LiveRoleDir(apply.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{layout.XrayConfigFileName: artifacts.XrayJSON, layout.RuntimeMetaFileName: artifacts.MetaJSON} {
		if err := os.WriteFile(filepath.Join(liveDir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	routing.load(t, artifacts.XrayJSON)
	if _, err := ChangeCommunication(load(), CommunicationRequest{Port: "31000", Path: "/moved"}); err != nil {
		t.Fatal(err)
	}
	action, err := handleServerApplyRequestChange(context.Background(), config.ApplyRequestPath())
	if err != nil || action != service.WatchFileHandled {
		t.Fatalf("action %q, %v; a restart was requested", action, err)
	}

	xray, err := os.ReadFile(filepath.Join(liveDir, layout.XrayConfigFileName))
	wantRoute := bytes.Replace(artifacts.XrayJSON, []byte(`"port": "62022"`), []byte(`"port": "31000,62022"`), 1)
	if err != nil || !bytes.Equal(xray, wantRoute) {
		t.Fatalf("only the control route may change: %v\n%s", err, xray)
	}
	if got := routing.controlPorts(); got != "31000-31000,62022-62022" {
		t.Fatalf("running control route ports = %q", got)
	}
	data, err := os.ReadFile(filepath.Join(liveDir, layout.RuntimeMetaFileName))
	if err != nil {
		t.Fatal(err)
	}
	var meta runtimeMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Control.Endpoint.Port != 31000 || meta.Control.Endpoint.Path != "/moved" {
		t.Fatalf("live endpoint not updated: %+v", meta.Control.Endpoint)
	}
}
