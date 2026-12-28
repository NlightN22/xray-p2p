package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

const (
	serverSubscriptionPortKey  = "subscription_port"
	serverSubscriptionUsersKey = "subscription_access"
)

// subscriptionToken is the Desired record of one user's URL.
type subscriptionToken struct {
	User  string `json:"user" toml:"user"`
	Token string `json:"token" toml:"token"`
}

func decodeSubscriptionTokens(doc map[string]any) ([]subscriptionToken, error) {
	raw := doc[serverSubscriptionUsersKey]
	if raw == nil {
		return nil, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encode subscription access: %w", err)
	}
	var tokens []subscriptionToken
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, fmt.Errorf("decode subscription access: %w", err)
	}
	return tokens, nil
}

func setSubscriptionTokens(doc map[string]any, tokens []subscriptionToken) {
	if len(tokens) == 0 {
		doc[serverSubscriptionUsersKey] = nil
		return
	}
	doc[serverSubscriptionUsersKey] = tokens
}

func findSubscriptionToken(tokens []subscriptionToken, user string) int {
	for idx, item := range tokens {
		if strings.EqualFold(strings.TrimSpace(item.User), strings.TrimSpace(user)) {
			return idx
		}
	}
	return -1
}

// moveSubscriptionToken renames the owner of a URL, or drops it for an empty name.
func moveSubscriptionToken(doc map[string]any, user, newUser string) error {
	tokens, err := decodeSubscriptionTokens(doc)
	if err != nil {
		return err
	}
	idx := findSubscriptionToken(tokens, user)
	if idx < 0 {
		return nil
	}
	if newUser == "" {
		tokens = append(tokens[:idx], tokens[idx+1:]...)
	} else {
		tokens[idx].User = newUser
	}
	setSubscriptionTokens(doc, tokens)
	return nil
}

func subscriptionTokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// buildSubscriptionAccess renders the Live view from the current server profile.
func buildSubscriptionAccess(cfg config.Config, users []trojanClient, tokens []subscriptionToken, certPath, keyPath string, directory *identitysync.Generation) (*controlplane.SubscriptionAccess, error) {
	port := parsePortOrDefault(cfg.Server.SubscriptionPort, 0)
	if port == 0 {
		return nil, nil
	}
	params, err := linkParamsFor(cfg.Server, controlHost(cfg, certPath), certPath, keyPath)
	if err != nil {
		return nil, err
	}
	access := &controlplane.SubscriptionAccess{Host: params.host, Port: port}
	serverName := strings.TrimSpace(cfg.Server.SubscriptionName)
	var names map[string]string
	if serverName != "" {
		names = directoryNames(directory)
	}
	for _, user := range users {
		idx := findSubscriptionToken(tokens, user.Email)
		if user.Disabled || idx < 0 || strings.TrimSpace(tokens[idx].Token) == "" {
			continue
		}
		plain, full, err := thirdPartyLinks(params, user)
		if err != nil {
			// One unusable credential must not stop the server configuration.
			logging.Warn("subscription link skipped", "user", user.Email, "err", err)
			continue
		}
		title, appLink := "", ""
		if serverName != "" {
			// Link stays as is: xp2p takes the user label from its name, and the
			// page offers it for pasting into xp2p.
			title = subscriptionTitle(personName(names, user.Email), serverName)
			appLink = renameLink(full, title)
		}
		access.Users = append(access.Users, controlplane.SubscriptionUser{
			Title: title, AppLink: appLink,
			TokenSHA256: subscriptionTokenDigest(tokens[idx].Token), UserLabel: user.Email, Link: full, PlainLink: plain,
		})
	}
	return access, nil
}
