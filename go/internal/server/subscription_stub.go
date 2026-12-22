//go:build !windows && !linux

package server

import (
	"context"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func PlanSubscriptionPort(config.ServerConfig, string, CommunicationRequest, bool) (int, error) {
	return 0, nil
}

func InitSubscriptionPort(config.ServerConfig, int) error { return nil }

func EnableSubscription(context.Context, config.ServerConfig, string) (int, error) {
	return 0, ErrUnsupported
}

func DisableSubscription(context.Context) error { return ErrUnsupported }

func RotateSubscription(context.Context, config.Config, string) (SubscriptionURL, error) {
	return SubscriptionURL{}, ErrUnsupported
}

func ShowSubscription(config.Config, string) (SubscriptionURL, error) {
	return SubscriptionURL{}, ErrUnsupported
}

func RevokeSubscription(context.Context, string) error { return ErrUnsupported }
