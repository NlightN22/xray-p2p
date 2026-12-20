package clientcmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/client"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

var requiredClientArtifacts = []string{layout.XrayConfigFileName, layout.RuntimeMetaFileName}

func runClientRun(ctx context.Context, cfg config.Config, args []string) int {
	fs := flag.NewFlagSet("xp2p client run", flag.ContinueOnError)
	fs.SetOutput(os.Stdout)
	heartbeatInterval, err := testHeartbeatInterval(2 * time.Second)
	if err != nil {
		logging.Error("xp2p client run: invalid test heartbeat interval", "err", err)
		return 2
	}

	path := fs.String("path", "", "client installation directory")
	configDir := fs.String("config-dir", "", "client configuration directory name")
	quiet := fs.Bool("quiet", false, "do not prompt for installation")
	autoInstall := fs.Bool("auto-install", false, "install automatically if missing")
	verbose := fs.Bool("verbose", false, "emit full-tunnel change details")
	hbEnabled := fs.Bool("heartbeat", true, "enable background heartbeat probes")
	hbInterval := fs.Duration("heartbeat-interval", heartbeatInterval, "frequency of heartbeat probes")
	hbTimeout := fs.Duration("heartbeat-timeout", 2*time.Second, "timeout per heartbeat probe")
	hbPort := fs.String("heartbeat-port", cfg.Server.Port, "diagnostics service port to probe")
	hbSocks := fs.String("heartbeat-socks", cfg.Client.SocksAddress, "SOCKS5 proxy for heartbeat (optional)")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		logging.Error("xp2p client run: failed to parse arguments", "err", err)
		return 2
	}
	if fs.NArg() > 0 {
		logging.Error("xp2p client run: unexpected arguments", "args", fs.Args())
		return 2
	}

	installDir := firstNonEmpty(*path, cfg.Client.InstallDir)
	configDirName := firstNonEmpty(*configDir, cfg.Client.ConfigDir)

	configDirPath, err := resolveClientConfigDirPath(installDir, configDirName)
	if err != nil {
		logging.Error("xp2p client run: resolve config dir failed", "err", err)
		return 1
	}

	installed, err := clientAssetsPresent(installDir, configDirPath)
	if err != nil {
		logging.Error("xp2p client run: installation check failed", "err", err)
		return 1
	}

	if !installed {
		if *autoInstall {
			logging.Info("xp2p client run: installing missing assets", "install_dir", installDir)
			if err := performClientInstall(ctx, cfg, installDir, configDirName); err != nil {
				logging.Error("xp2p client run: auto-install failed", "err", err)
				return 1
			}
		} else {
			if *quiet {
				logging.Error("xp2p client run: installation missing and --quiet specified (use --auto-install)")
				return 1
			}
			ok, promptErr := promptYesNoFunc(fmt.Sprintf("Install client into %s?", installDir))
			if promptErr != nil {
				logging.Error("xp2p client run: prompt failed", "err", promptErr)
				return 1
			}
			if !ok {
				logging.Error("xp2p client run: installation required to proceed")
				return 1
			}
			if err := performClientInstall(ctx, cfg, installDir, configDirName); err != nil {
				logging.Error("xp2p client run: manual install failed", "err", err)
				return 1
			}
		}
	}

	if err := ensureClientApplyRequestIfDesiredOnly(); err != nil {
		logging.Error("xp2p client run: apply request check failed", "err", err)
		return 1
	}

	cancelDiagnostics := startDiagnostics(ctx, cfg.Client.DiagPort)
	if cancelDiagnostics != nil {
		defer cancelDiagnostics()
	}

	opts := client.RunOptions{
		InstallDir: installDir,
		ConfigDir:  configDirName,
		Heartbeat: client.HeartbeatOptions{
			Enabled:      *hbEnabled,
			Interval:     *hbInterval,
			Timeout:      *hbTimeout,
			Port:         firstNonEmpty(strings.TrimSpace(*hbPort), cfg.Server.Port),
			SocksAddress: firstNonEmpty(strings.TrimSpace(*hbSocks), cfg.Client.SocksAddress),
		},
		TunEnabled:        cfg.Client.TunEnabled,
		TunName:           cfg.Client.TunName,
		TunMTU:            cfg.Client.TunMTU,
		TunAddr:           cfg.Client.TunAddr,
		TunMode:           cfg.Client.TunMode,
		RouteTable:        cfg.Client.RouteTable,
		PolicyPriority:    cfg.Client.PolicyPriority,
		DNSServers:        cfg.Client.DNSServers,
		FullTunnelVerbose: cfg.Client.FullTunnelVerbose || *verbose,
		FullTunnelTag:     cfg.Client.FullTunnelTag,
	}

	if err := clientRunFunc(ctx, opts); err != nil {
		logging.Error("xp2p client run failed", "err", err)
		return 1
	}

	return 0
}

func testHeartbeatInterval(fallback time.Duration) (time.Duration, error) {
	if os.Getenv("XP2P_TEST_MODE") != "1" {
		return fallback, nil
	}
	value := strings.TrimSpace(os.Getenv("XP2P_TEST_HEARTBEAT_INTERVAL"))
	if value == "" {
		return fallback, nil
	}
	interval, err := time.ParseDuration(value)
	if err != nil || interval <= 0 {
		return 0, fmt.Errorf("XP2P_TEST_HEARTBEAT_INTERVAL must be a positive duration")
	}
	return interval, nil
}

func performClientInstall(ctx context.Context, cfg config.Config, installDir, configDirName string) error {
	opts := client.InstallOptions{
		InstallDir:     installDir,
		ConfigDir:      configDirName,
		ServerAddress:  cfg.Client.ServerAddress,
		ServerPort:     cfg.Client.ServerPort,
		User:           cfg.Client.User,
		Password:       cfg.Client.Password,
		ServerName:     cfg.Client.ServerName,
		AllowInsecure:  cfg.Client.AllowInsecure,
		TunEnabled:     cfg.Client.TunEnabled,
		TunEnabledSet:  true,
		TunName:        cfg.Client.TunName,
		TunMTU:         cfg.Client.TunMTU,
		TunAddr:        cfg.Client.TunAddr,
		TunMode:        cfg.Client.TunMode,
	}
	return clientInstallFunc(ctx, opts)
}

func clientAssetsPresent(installDir, configDirPath string) (bool, error) {
	binaryName := "xray.exe"
	if runtime.GOOS != "windows" {
		binaryName = "xray"
	}
	binPath := filepath.Join(installDir, layout.BinDirName, binaryName)
	if info, err := os.Stat(binPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("stat %s: %w", binPath, err)
	} else if info.IsDir() {
		return false, fmt.Errorf("expected file at %s", binPath)
	}

	_ = configDirPath
	liveConfigDir, err := config.LiveRoleDir(apply.RoleClient)
	if err != nil {
		return false, err
	}
	if ok, err := configFilesPresent(liveConfigDir, requiredClientArtifacts); err != nil {
		return false, fmt.Errorf("stat %s: %w", liveConfigDir, err)
	} else if ok {
		return true, nil
	}

	if ok, err := desiredInputsPresent(apply.RoleClient); err != nil {
		return false, err
	} else if ok {
		return true, nil
	}
	return false, nil
}

func configFilesPresent(dir string, names []string) (bool, error) {
	for _, name := range names {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, fmt.Errorf("stat %s: %w", path, err)
		}
	}
	return true, nil
}

func resolveClientConfigDirPath(installDir, configDir string) (string, error) {
	cfgDir := strings.TrimSpace(configDir)
	if cfgDir == "" {
		cfgDir = client.DefaultClientConfigDir
	}
	if filepath.IsAbs(cfgDir) {
		return cfgDir, nil
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(config.ConfigRoot(), cfgDir), nil
	}
	return filepath.Join(installDir, cfgDir), nil
}

func ensureClientApplyRequestIfDesiredOnly() error {
	liveConfigDir, err := config.LiveRoleDir(apply.RoleClient)
	if err != nil {
		return err
	}
	livePresent, err := configFilesPresent(liveConfigDir, requiredClientArtifacts)
	if err != nil {
		return err
	}
	if livePresent {
		return nil
	}

	desiredPresent, err := desiredInputsPresent(apply.RoleClient)
	if err != nil {
		return err
	}
	if !desiredPresent {
		return nil
	}

	applyPath := config.ApplyRequestPath()
	if _, err := os.Stat(applyPath); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	req, err := apply.NewRequest(apply.RoleClient)
	if err != nil {
		return err
	}
	if err := apply.WriteRequest(applyPath, req, config.AuditLogPath()); err != nil {
		return err
	}
	logging.Info("xp2p client run: apply request recorded for pending-only configuration",
		"desired_config", config.ConfigPath(layout.ClientConfigFileName),
		"extensions_dir", config.ConfigPath(layout.ClientConfigDir),
	)
	return nil
}

func desiredInputsPresent(role string) (bool, error) {
	desiredConfig, err := config.DesiredConfigPathForRole(role)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(desiredConfig); err == nil {
		return true, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return false, nil
}
