package server

import (
	"github.com/NlightN22/xray-p2p/go/internal/forward"
	"github.com/NlightN22/xray-p2p/go/internal/redirect"
)

type desiredServerConfig struct {
	Reverse   serverReverseState
	Redirects []redirect.Rule
	Forwards  []forward.Rule
	Users     []trojanClient
	// Subscriptions holds the per-user subscription URL tokens.
	Subscriptions []subscriptionToken
}

func loadServerDesiredConfig(installDir string) (desiredServerConfig, error) {
	return loadServerDesiredConfigFromPath(serverStatePath(installDir))
}

func loadServerDesiredConfigFromPath(path string) (desiredServerConfig, error) {
	doc, err := loadServerStateDoc(path)
	if err != nil {
		return desiredServerConfig{}, err
	}
	reverse, err := decodeServerReverseState(doc)
	if err != nil {
		return desiredServerConfig{}, err
	}
	redirects, err := decodeServerRedirectRules(doc)
	if err != nil {
		return desiredServerConfig{}, err
	}
	forwards, err := decodeServerForwardRules(doc)
	if err != nil {
		return desiredServerConfig{}, err
	}
	users, err := decodeServerTrojanUsers(doc)
	if err != nil {
		return desiredServerConfig{}, err
	}
	subscriptions, err := decodeSubscriptionTokens(doc)
	if err != nil {
		return desiredServerConfig{}, err
	}
	reverse = normalizeReverse(reverse)
	if redirects == nil {
		redirects = []redirect.Rule{}
	}
	if forwards == nil {
		forwards = []forward.Rule{}
	}
	if users == nil {
		users = []trojanClient{}
	}
	return desiredServerConfig{
		Reverse:   reverse,
		Redirects: redirects,
		Forwards:  forwards,
		Users:     users,

		Subscriptions: subscriptions,
	}, nil
}
