package server

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/xray"
	"github.com/NlightN22/xray-p2p/go/internal/xrayconfig"
)

func provisionNativeReverse(doc map[string]any, desired desiredServerConfig, cfg xrayconfig.ServerXrayConfig) error {
	version, err := xray.PinnedVersion()
	if err != nil || version != "26.11.9" {
		return err
	}
	return buildNativeReverse(doc, desired, cfg)
}

func buildNativeReverse(doc map[string]any, desired desiredServerConfig, cfg xrayconfig.ServerXrayConfig) error {
	accounts := []any{}
	outbounds, _ := doc["outbounds"].([]any)
	for _, tag := range sortedReverseTags(desired.Reverse) {
		channel := desired.Reverse[tag]
		found := false
		for _, user := range activeServerUsers(desired.Users) {
			if channel.Disabled {
				continue
			}
			if channel.UserID != "" && !strings.EqualFold(strings.TrimSpace(user.Email), strings.TrimSpace(channel.UserID)) {
				continue
			}
			found = true
			credentials := []string{user.Password}
			if user.PreviousCredentialForRotation != "" && time.Now().UTC().Before(user.RotationExpiresAt) {
				credentials = append(credentials, user.PreviousCredentialForRotation)
			}
			for _, secret := range credentials {
				domain := strings.TrimSpace(channel.Domain)
				if domain == "" {
					domain = channel.Tag
				}
				id, err := identity.ReverseCredential(secret, domain)
				if err != nil {
					return err
				}
				accounts = append(accounts, map[string]any{"id": id, "email": "reverse-" + id,
					"reverse": map[string]any{"tag": channel.Tag}})
			}
		}
		if !found {
			outbounds = append(outbounds, map[string]any{"tag": channel.Tag, "protocol": "blackhole", "settings": map[string]any{}})
		}
	}
	doc["outbounds"] = outbounds
	if len(accounts) == 0 {
		return nil
	}
	inbounds, _ := doc["inbounds"].([]any)
	for _, raw := range inbounds {
		inbound, _ := raw.(map[string]any)
		if inbound["tag"] != cfg.Inbounds.Trojan.Tag {
			continue
		}
		settings, _ := inbound["settings"].(map[string]any)
		if inbound["protocol"] == "vless" {
			users, _ := settings["clients"].([]any)
			settings["clients"] = append(users, accounts...)
			return nil
		}
		stream, _ := inbound["streamSettings"].(map[string]any)
		if stream["security"] != "tls" {
			return fmt.Errorf("native reverse registration requires the public TLS listener")
		}
		_, apiPort, err := net.SplitHostPort(cfg.Logs.API.Listen)
		if err != nil {
			return fmt.Errorf("derive reverse listener from API address: %w", err)
		}
		port, err := strconv.Atoi(apiPort)
		if err != nil || port < 1 || port >= 65535 {
			return fmt.Errorf("API port must leave room for the reverse listener")
		}
		port++
		for _, raw := range inbounds {
			other, _ := raw.(map[string]any)
			if fmt.Sprint(other["port"]) == strconv.Itoa(port) {
				return fmt.Errorf("reverse listener port %d conflicts with inbound %v", port, other["tag"])
			}
		}
		settings["fallbacks"] = []any{map[string]any{"dest": net.JoinHostPort("127.0.0.1", strconv.Itoa(port))}}
		doc["inbounds"] = append(inbounds, map[string]any{
			"tag": "reverse-registration", "listen": "127.0.0.1", "port": port, "protocol": "vless",
			"settings":       map[string]any{"decryption": "none", "clients": accounts},
			"streamSettings": map[string]any{"network": "tcp", "security": "none"},
		})
		return nil
	}
	return fmt.Errorf("native reverse registration requires the managed tunnel inbound")
}

func nativeReverseHasUser(channel serverReverseChannel, users []trojanClient) bool {
	for _, user := range activeServerUsers(users) {
		if channel.UserID == "" || strings.EqualFold(strings.TrimSpace(user.Email), strings.TrimSpace(channel.UserID)) {
			return true
		}
	}
	return false
}
