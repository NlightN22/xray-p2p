package servercmd

import (
	"context"
	"errors"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/server"
)

type serverCertSetOptions struct {
	Path      string
	ConfigDir string
	CertStore string
	Cert      string
	Key       string
	Host      string
	Force     bool
	Quiet     bool
}

func runServerCertSet(ctx context.Context, cfg config.Config, opts serverCertSetOptions) int {
	explicitHost := strings.TrimSpace(opts.Host)
	certStore := firstNonEmpty(opts.CertStore, cfg.Server.CertificateStore)
	hasPath := strings.TrimSpace(opts.Cert) != "" || strings.TrimSpace(opts.Key) != ""
	hasStore := strings.TrimSpace(certStore) != ""
	hostValue := explicitHost
	autoDetected := false
	if hostValue == "" && !hasPath {
		if hasStore {
			hostValue = ""
		} else {
			// Install does not record the host, but its certificate names it.
			value, detected, err := determineInstallHost(ctx, "", firstNonEmpty(cfg.Server.Host, serverCertHostFunc()))
			if err != nil {
				logging.Error("xp2p server cert set: failed to resolve public host", "err", err)
				return 1
			}
			hostValue = value
			autoDetected = detected
		}
	}
	if autoDetected {
		logging.Info("xp2p server cert set: detected public host", "host", hostValue)
	}

	certOpts := server.CertificateOptions{
		InstallDir:       firstNonEmpty(opts.Path, cfg.Server.InstallDir),
		ConfigDir:        firstNonEmpty(opts.ConfigDir, cfg.Server.ConfigDir),
		CertificateStore: certStore,
		CertificateFile:  strings.TrimSpace(opts.Cert),
		KeyFile:          strings.TrimSpace(opts.Key),
		Host:             hostValue,
		Force:            opts.Force,
	}

	return applyServerCertificate(ctx, certOpts, opts.Quiet)
}

func applyServerCertificate(ctx context.Context, opts server.CertificateOptions, quiet bool) int {
	err := serverSetCertFunc(ctx, opts)
	if err == nil {
		logging.Info("xp2p server cert set completed",
			"install_dir", opts.InstallDir,
			"config_dir", opts.ConfigDir,
		)
		return 0
	}

	if errors.Is(err, server.ErrCertificateConfigured) && !opts.Force {
		if quiet {
			opts.Force = true
			if err = serverSetCertFunc(ctx, opts); err == nil {
				logging.Info("xp2p server cert set completed",
					"install_dir", opts.InstallDir,
					"config_dir", opts.ConfigDir,
				)
				return 0
			}
			logging.Error("xp2p server cert set failed", "err", err)
			return 1
		}

		ok, promptErr := promptYesNoFunc("TLS already configured. Replace existing certificate?")
		if promptErr != nil {
			logging.Error("xp2p server cert set: prompt failed", "err", promptErr)
			return 1
		}
		if !ok {
			logging.Info("xp2p server cert set cancelled by user")
			return 0
		}

		opts.Force = true
		if err = serverSetCertFunc(ctx, opts); err == nil {
			logging.Info("xp2p server cert set completed",
				"install_dir", opts.InstallDir,
				"config_dir", opts.ConfigDir,
			)
			return 0
		}
	}

	logging.Error("xp2p server cert set failed", "err", err)
	return 1
}
