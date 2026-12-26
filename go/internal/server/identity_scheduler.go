//go:build windows || linux

package server

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/service"
)

var IdentitySnapshotFetcher identitysync.Fetcher

func startIdentitySyncScheduler(ctx context.Context, cfg config.Config) service.StopFunc {
	provider, ok := identityProviderRef(cfg)
	if !ok {
		return func(context.Context) error { return nil }
	}
	schedulerCtx, cancel := context.WithCancel(ctx)
	interval, err := time.ParseDuration(strings.TrimSpace(cfg.Server.IdentityProvider.Interval))
	if err != nil || interval <= 0 {
		interval = 15 * time.Minute
	}
	fetcher := IdentitySnapshotFetcher
	if fetcher == nil {
		fetcher = identitysync.ConfigFetcher{Config: cfg.Server.IdentityProvider}
	}
	service := identitysync.Service{
		Store:   identitysync.DefaultStore(),
		Fetcher: fetcher,
	}
	runOnce := func() {
		current, currentProvider := service, provider
		// Provider settings follow the Desired file without a restart.
		if latest, ref, found := reloadIdentityProvider(); found {
			if ref.InstanceID == "" {
				return
			}
			currentProvider = ref
			if IdentitySnapshotFetcher == nil {
				current.Fetcher = identitysync.ConfigFetcher{Config: latest.Server.IdentityProvider}
			}
		}
		runIdentitySyncOnce(schedulerCtx, current, currentProvider)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runOnce()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-schedulerCtx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()
	var stopOnce sync.Once
	return func(ctx context.Context) error {
		stopOnce.Do(cancel)
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return fmt.Errorf("identity sync scheduler shutdown: %w", ctx.Err())
		}
	}
}

// reloadIdentityProvider reads the Desired file; a missing or unreadable file
// keeps the settings the service started with.
func reloadIdentityProvider() (config.Config, identitysync.ProviderRef, bool) {
	path := config.ConfigPath(layout.ServerConfigFileName)
	if _, err := os.Stat(path); err != nil {
		return config.Config{}, identitysync.ProviderRef{}, false
	}
	cfg, err := config.Load(config.Options{Path: path, AllowInvalid: true})
	if err != nil {
		logging.Warn("identity provider settings reload failed", "err", err)
		return config.Config{}, identitysync.ProviderRef{}, false
	}
	ref, _ := identityProviderRef(cfg)
	return cfg, ref, true
}

func runIdentitySyncOnce(ctx context.Context, service identitysync.Service, provider identitysync.ProviderRef) {
	status, result, err := service.SyncAndApply(ctx, provider, func(ctx context.Context) (string, error) {
		applyResult, applyErr := ApplyIdentityRuntime(ctx)
		return string(applyResult), applyErr
	})
	if err != nil {
		logging.Warn("identity sync failed", "provider", provider.InstanceID, "err", err)
		return
	}
	logging.Info("identity sync completed", "provider", provider.InstanceID, "status", string(status.State))
	logging.Info("identity runtime apply completed", "provider", provider.InstanceID, "result", result)
}

func identityProviderRef(cfg config.Config) (identitysync.ProviderRef, bool) {
	rawKind := strings.TrimSpace(cfg.Server.IdentityProvider.Kind)
	instanceID := strings.TrimSpace(cfg.Server.IdentityProvider.InstanceID)
	if rawKind == "" && instanceID == "" {
		return identitysync.ProviderRef{}, false
	}
	return identitysync.ProviderRef{
		InstanceID: instanceID,
		Kind:       identitysync.ProviderKind(rawKind),
		Scope:      cfg.Server.IdentityProvider.GroupIDs,
	}, true
}
