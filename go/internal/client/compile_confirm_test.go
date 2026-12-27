package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

// Recompiling unchanged Desired must not look like a new configuration, or a
// client that refreshes its subscription would never confirm one.
func TestRecompiledStateStaysConfirmed(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "xp2p-client.toml")
	body := `
[client]
  endpoints = [{ address = "127.0.0.1", hostname = "127.0.0.1", password = "secret", port = 443, profile = "trojan-tls", protocol = "trojan", security = "tls", tag = "proxy-local", transport = "tcp", user = "alice" }]
`
	if err := os.WriteFile(configPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	boot := apply.Boot{
		Role:      apply.RoleClient,
		StateRoot: dir,
		LiveDir:   filepath.Join(dir, "live"),
		LkgDir:    filepath.Join(dir, "lkg"),
		ErrorPath: filepath.Join(dir, "apply.error"),
	}
	publish := func() []byte {
		t.Helper()
		artifacts, err := compileDesired(configPath, filepath.Join(dir, "extensions"))
		if err != nil {
			t.Fatal(err)
		}
		err = apply.ReplaceRoleLiveDir(boot.LiveDir, boot.LkgDir+".previous", map[string][]byte{
			layout.XrayConfigFileName:  artifacts.XrayJSON,
			layout.RuntimeMetaFileName: artifacts.MetaJSON,
		})
		if err != nil {
			t.Fatal(err)
		}
		return artifacts.MetaJSON
	}
	first := publish()
	if err := boot.Confirm(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	second := publish()
	if bytes.Equal(first, second) {
		t.Fatal("expected the recompiled metadata to carry new times")
	}
	for range apply.MaxBootFailures {
		boot.Finish("", apply.AsConfigError(errors.New("xray-core exited")))
	}
	got, err := os.ReadFile(filepath.Join(boot.LiveDir, layout.RuntimeMetaFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, second) {
		t.Fatal("a recompiled configuration was treated as unconfirmed and rolled back")
	}
}
