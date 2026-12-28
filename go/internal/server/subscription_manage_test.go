//go:build linux || windows

package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

func TestSubscriptionLifecycle(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", dir)
	t.Setenv("XP2P_LOG_ROOT", dir)
	path := config.ConfigPath(layout.ServerConfigFileName)
	if err := os.WriteFile(path, []byte("[server]\nhost = \"edge.example\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	load := func() config.Config {
		cfg, err := config.Load(config.Options{Path: path, AllowInvalid: true})
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	access := func() *controlplane.SubscriptionAccess {
		desired, err := loadServerDesiredConfigFromPath(path)
		if err != nil {
			t.Fatal(err)
		}
		value, err := buildSubscriptionAccess(load(), activeServerUsers(desired.Users), desired.Subscriptions, "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	configDir := filepath.Join(dir, layout.ServerConfigDir)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AddUser(ctx, AddUserOptions{InstallDir: dir, ConfigDir: configDir, UserID: "anna", Password: "password", Host: "edge.example"}); err != nil {
		t.Fatal(err)
	}
	if access() != nil {
		t.Fatal("subscriptions must be disabled by default")
	}
	if _, err := RotateSubscription(ctx, load(), "anna"); err == nil {
		t.Fatal("a URL requires an enabled listener")
	}
	port, err := EnableSubscription(ctx, load().Server, "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := RotateSubscription(ctx, load(), "ANNA")
	if err != nil || first.User != "anna" || !strings.HasPrefix(first.URL, "https://edge.example:") {
		t.Fatalf("rotate: %+v, %v", first, err)
	}
	if shown, err := ShowSubscription(load(), "anna"); err != nil || shown.URL != first.URL {
		t.Fatalf("show: %v", err)
	}
	second, err := RotateSubscription(ctx, load(), "anna")
	if err != nil || second.URL == first.URL {
		t.Fatalf("rotate again: %v", err)
	}
	token := second.URL[strings.LastIndex(second.URL, "/")+1:]
	published := access()
	if published.Port != port || len(published.Users) != 1 || published.Users[0].TokenSHA256 != subscriptionTokenDigest(token) {
		t.Fatalf("published: port %d, users %d", published.Port, len(published.Users))
	}
	if err := UpdateUser(ctx, UpdateUserOptions{UserID: "anna", NewUserID: "bella", NewUserSet: true}); err != nil {
		t.Fatal(err)
	}
	if shown, err := ShowSubscription(load(), "bella"); err != nil || shown.URL != second.URL {
		t.Fatalf("rename lost the URL: %v", err)
	}
	if err := RevokeSubscription(ctx, "bella"); err != nil {
		t.Fatal(err)
	}
	if len(access().Users) != 0 {
		t.Fatal("revoked user is still published")
	}
	if _, err := RotateSubscription(ctx, load(), "bella"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveUser(ctx, RemoveUserOptions{InstallDir: dir, ConfigDir: configDir, UserID: "bella"}); err != nil {
		t.Fatal(err)
	}
	if desired, err := loadServerDesiredConfigFromPath(path); err != nil || len(desired.Subscriptions) != 0 {
		t.Fatalf("removed user kept a token: %v", err)
	}
	if err := DisableSubscription(ctx); err != nil || access() != nil {
		t.Fatalf("disable: %v", err)
	}
}

func TestSubscriptionXHTTPLinks(t *testing.T) {
	t.Setenv("XP2P_CONFIG_ROOT", t.TempDir())
	cfg := config.Config{}
	cfg.Server.Host = "edge.example"
	cfg.Server.SubscriptionPort = "31944"
	cfg.Server.Profile = string(tunnel.ProfileVLESSXHTTPTLS)
	cfg.Server.TrojanPort = "8443"
	cfg.Server.XHTTP.Path = "/p"
	users := []trojanClient{{Email: "anna", Password: "550e8400-e29b-41d4-a716-446655440000"}, {Email: "off", Password: "550e8400-e29b-41d4-a716-446655440001", Disabled: true}}
	tokens := []subscriptionToken{{User: "anna", Token: "a"}, {User: "off", Token: "b"}}
	access, err := buildSubscriptionAccess(cfg, users, tokens, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(access.Users) != 1 {
		t.Fatalf("disabled user must not be published: %d", len(access.Users))
	}
	user := access.Users[0]
	if !strings.Contains(user.Link, "maxConnections") || strings.Contains(user.PlainLink, "extra=") {
		t.Fatalf("unexpected links: %q %q", user.Link, user.PlainLink)
	}
}
