//go:build linux

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/bootstrapapply"
	"github.com/NlightN22/xray-p2p/go/internal/cli/modemgr"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/health"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/linuxnet"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/openwrt"
	"github.com/NlightN22/xray-p2p/go/internal/preflight"
	"github.com/NlightN22/xray-p2p/go/internal/xray"
)

var (
	ensureServerOpenWrtTunInterfaceContextFunc = openwrt.EnsureTunInterfaceContext
	ensureServerTunInterfaceContextFunc        = linuxnet.EnsureTunInterfaceContext
)

// Run launches xray-core using the installed server configuration directory and blocks until completion.
func Run(ctx context.Context, opts RunOptions) (retErr error) {
	if err := ctx.Err(); err != nil {
		return err
	}

	installDir, err := resolveInstallDir(opts.InstallDir)
	if err != nil {
		return err
	}

	liveConfigDir, err := config.LiveRoleDir(apply.RoleServer)
	if err != nil {
		return err
	}
	desiredExtensionsDir, err := config.DesiredExtensionsDirForRole(apply.RoleServer)
	if err != nil {
		return err
	}

	appliedStatePath := filepath.Clean(config.ConfigPath(layout.ServerAppliedStateFileName))

	if err := seedApplyRequestOnServiceStart(apply.RoleServer, liveConfigDir, desiredExtensionsDir); err != nil {
		return err
	}
	_, pendingApplied, request, err := applyPendingIfRequested(apply.RoleServer)
	if err != nil {
		return err
	}
	boot, err := bootstrapapply.Boot(apply.RoleServer)
	if err != nil {
		return err
	}
	stopConfirm := func() {}
	defer func() {
		stopConfirm()
		// A shutdown kills child commands; that is not a failure.
		if ctx.Err() != nil {
			return
		}
		requestID := ""
		if pendingApplied {
			requestID = request.ID
		}
		boot.Finish(requestID, retErr)
	}()
	meta, metaErr := loadLiveRuntimeMeta(liveConfigDir)
	if metaErr != nil {
		return metaErr
	}
	desired := meta.Desired
	opts.TunEnabled = meta.TunEnabled
	opts.TunName = meta.TunName
	opts.TunMTU = meta.TunMTU
	opts.TunAddr = meta.TunAddr

	xrayPath, err := xray.ResolveBinaryPathForInstallDir(installDir)
	if err != nil {
		return err
	}

	if stat, err := os.Stat(liveConfigDir); err != nil || !stat.IsDir() {
		if err != nil {
			return fmt.Errorf("configuration directory not found at %s: %w", liveConfigDir, err)
		}
		return fmt.Errorf("%s is not a directory", liveConfigDir)
	}

	configDir := liveConfigDir
	if err := syncXrayAssets(ctx, meta, xrayPath, configDir); err != nil {
		return err
	}
	appliedState, err := loadServerAppliedState(appliedStatePath)
	if err != nil {
		return err
	}

	tunEnabled := opts.TunEnabled
	if err := preflight.CheckTun(ctx, preflight.TunConfig{
		Enabled: tunEnabled,
		Name:    opts.TunName,
		Addr:    opts.TunAddr,
		MTU:     opts.TunMTU,
	}); err != nil {
		return err
	}
	if tunEnabled {
		if err := linuxnet.RemoveTunInterfacesExceptContext(ctx, opts.TunName, "xp2pc", "xp2ps"); err != nil {
			return err
		}
		if err := ensureServerTunSetup(ctx, opts); err != nil {
			return apply.AsConfigError(tunSetupErrorWithHint("server run", err))
		}
	} else {
		if err := openwrt.RemoveTunInterfaceIfManagedContext(ctx, opts.TunName); err != nil {
			return err
		}
		if err := linuxnet.RemoveTunInterfaceIfManagedContext(ctx, opts.TunName); err != nil {
			return err
		}
	}

	if !appliedState.matches(desired.Reverse, desired.Redirects, desired.Forwards, tunEnabled, opts.TunName, opts.TunMTU, opts.TunAddr) {
		if err := modemgr.ApplyNatRedirectMode(modeLabel(tunEnabled)); err != nil {
			return err
		}
		if err := saveServerAppliedState(appliedStatePath, desired.Reverse, desired.Redirects, desired.Forwards, tunEnabled, opts.TunName, opts.TunMTU, opts.TunAddr); err != nil {
			return err
		}
	}

	runErr := runXrayWithConfig(
		ctx,
		xrayPath,
		filepath.Join(configDir, layout.XrayConfigFileName),
		installDir,
		nil,
		func() error {
			if !tunEnabled {
				return nil
			}
			if err := linuxnet.EnsureTunAddressContext(ctx, opts.TunName, opts.TunAddr, opts.TunMTU); err != nil {
				return fmt.Errorf("set up tun address: %w", err)
			}
			if err := applyRedirectRoutesContext(ctx, opts.TunName, opts.TunAddr, desired.Redirects); err != nil {
				return fmt.Errorf("set up redirect routes: %w", err)
			}
			return nil
		},
		func(readyCtx context.Context) error {
			addr, err := resolveServerSocksAddress(filepath.Join(configDir, layout.XrayConfigFileName))
			if err != nil {
				logging.Warn("server socks health check using defaults", "err", err)
			}
			if err := health.WaitForSocksProxy(readyCtx, addr, socksHealthTimeout, socksHealthInterval); err != nil {
				return err
			}
			stopConfirm = boot.Watch(readyCtx)
			return nil
		},
	)
	if runErr != nil && errors.Is(runErr, context.Canceled) {
		logging.Info("server run canceled")
		return nil
	}
	return runErr
}

func ensureServerTunSetup(ctx context.Context, opts RunOptions) error {
	if err := ensureServerOpenWrtTunInterfaceContextFunc(ctx, opts.TunName, opts.TunAddr); err != nil {
		return err
	}
	return ensureServerTunInterfaceContextFunc(ctx, opts.TunName, opts.TunAddr, opts.TunMTU)
}

func tunSetupErrorWithHint(action string, err error) error {
	return fmt.Errorf("tun setup failed during %s: %w (set XP2P_SERVER_TUN_ENABLED=false or run \"xp2p server mode proxy\")", action, err)
}
