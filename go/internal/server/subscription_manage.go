//go:build windows || linux

package server

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/subscriptionpage"
)

// EnableSubscription opens the subscription listener on the requested or a free port.
func EnableSubscription(ctx context.Context, cfg config.ServerConfig, requested string) (int, error) {
	communication, err := CurrentCommunication(cfg)
	if err != nil {
		return 0, err
	}
	port, err := PlanSubscriptionPort(cfg, requested, CommunicationRequest{Port: strconv.Itoa(communication.Port)}, false)
	if err != nil {
		return 0, err
	}
	return port, updateServerSubscription(ctx, func(doc map[string]any) error {
		doc[serverSubscriptionPortKey] = strconv.Itoa(port)
		return nil
	})
}

// DisableSubscription closes the listener and keeps the issued URLs.
func DisableSubscription(ctx context.Context) error {
	return updateServerSubscription(ctx, func(doc map[string]any) error {
		doc[serverSubscriptionPortKey] = nil
		return nil
	})
}

// RotateSubscription issues a user's URL, invalidating any earlier one.
func RotateSubscription(ctx context.Context, cfg config.Config, userID string) (SubscriptionURL, error) {
	token, err := identity.NewSubscriptionToken()
	if err != nil {
		return SubscriptionURL{}, err
	}
	var user string
	err = updateServerSubscription(ctx, func(doc map[string]any) error {
		tokens, name, err := userSubscriptionTokens(doc, userID)
		if err != nil {
			return err
		}
		user = name
		if idx := findSubscriptionToken(tokens, name); idx >= 0 {
			tokens[idx].Token = token
		} else {
			tokens = append(tokens, subscriptionToken{User: name, Token: token})
		}
		setSubscriptionTokens(doc, tokens)
		return nil
	})
	if err != nil {
		return SubscriptionURL{}, err
	}
	return subscriptionURL(cfg, user, token)
}

// ShowSubscription returns the URL issued to a user.
func ShowSubscription(cfg config.Config, userID string) (SubscriptionURL, error) {
	doc, err := loadServerStateDoc(pendingConfigPath())
	if err != nil {
		return SubscriptionURL{}, err
	}
	tokens, user, err := userSubscriptionTokens(doc, userID)
	if err != nil {
		return SubscriptionURL{}, err
	}
	idx := findSubscriptionToken(tokens, user)
	if idx < 0 {
		return SubscriptionURL{}, fmt.Errorf("user %s has no subscription URL", user)
	}
	return subscriptionURL(cfg, user, tokens[idx].Token)
}

// RevokeSubscription removes a user's URL.
func RevokeSubscription(ctx context.Context, userID string) error {
	return updateServerSubscription(ctx, func(doc map[string]any) error {
		_, user, err := userSubscriptionTokens(doc, userID)
		if err != nil {
			return err
		}
		return moveSubscriptionToken(doc, user, "")
	})
}

func updateServerSubscription(ctx context.Context, update func(map[string]any) error) error {
	doc, err := loadServerStateDoc(pendingConfigPath())
	if err != nil {
		return err
	}
	if err := update(doc); err != nil {
		return err
	}
	return commitServerRuntimeDoc(ctx, doc)
}

// userSubscriptionTokens also returns the stored spelling of an existing user.
func userSubscriptionTokens(doc map[string]any, userID string) ([]subscriptionToken, string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, "", errUserIDRequired
	}
	desired, err := loadServerDesiredConfigFromPath(pendingConfigPath())
	if err != nil {
		return nil, "", err
	}
	tokens, err := decodeSubscriptionTokens(doc)
	if err != nil {
		return nil, "", err
	}
	for _, user := range desired.Users {
		if strings.EqualFold(strings.TrimSpace(user.Email), userID) {
			return tokens, strings.TrimSpace(user.Email), nil
		}
	}
	return nil, "", fmt.Errorf("user %s not found", userID)
}

func subscriptionURL(cfg config.Config, user, token string) (SubscriptionURL, error) {
	certPath := strings.TrimSpace(cfg.Server.CertificateFile)
	if certPath == "" && defaultTLSConfigured() {
		certPath = defaultCertPath()
	}
	keyPath := strings.TrimSpace(cfg.Server.KeyFile)
	if keyPath == "" && defaultTLSConfigured() {
		keyPath = defaultKeyPath()
	}
	host := controlHost(cfg, certPath)
	port := parsePortOrDefault(cfg.Server.SubscriptionPort, 0)
	result := SubscriptionURL{User: user, SelfSigned: controlTLSMetadata(host, certPath, keyPath).SelfSigned}
	if port == 0 {
		return result, fmt.Errorf("subscriptions are disabled on this server")
	}
	if host == "" {
		return result, fmt.Errorf("server host is not configured")
	}
	result.URL = subscriptionpage.URL(host, port, token)
	return result, nil
}
