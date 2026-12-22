package root

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/NlightN22/xray-p2p/go/internal/client"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/diagnostics/ping"
	"github.com/NlightN22/xray-p2p/go/internal/server"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

const tunnelConfigSentinel = "__xp2p_tunnel_config__"

type pingCommandOptions struct {
	Host           string
	Count          int
	TimeoutSec     int
	Port           int
	Path           string
	Protocol       string
	Continuous     bool
	TunnelEndpoint string
	EndpointTag    string
	EndpointIndex  int
}

func newPingCommand(cfg func() config.Config) *cobra.Command {
	opts := pingCommandOptions{
		Count:      4,
		TimeoutSec: 0,
	}

	cmd := &cobra.Command{
		Use:   "ping <host>",
		Short: "Send diagnostic ping requests to xp2p agents",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Host = args[0]
			code := runPingCommand(commandContext(cmd), cfg(), opts)
			if code != 0 {
				return exitError{code: code}
			}
			return nil
		},
	}

	flags := cmd.Flags()
	flags.IntVarP(&opts.Count, "count", "N", opts.Count, "number of echo requests to send")
	flags.IntVarP(&opts.TimeoutSec, "timeout", "t", opts.TimeoutSec, "per-request timeout in seconds (optional)")
	flags.IntVarP(&opts.Port, "port", "P", opts.Port, "target port (default 62022)")
	flags.StringVarP(&opts.Path, "communication-path", "Y", "", "communication URL path of the target")
	flags.StringVarP(&opts.Protocol, "proto", "o", "", "probe protocol: https (default, alias tcp) or udp")
	flags.BoolVarP(&opts.Continuous, "continuous", "C", false, "send ping requests until interrupted")
	flags.StringVarP(&opts.TunnelEndpoint, "tunnel", "T", "", "route ping through xp2p tunnel (SOCKS5 host:port); omit value to auto-detect from xp2p config")
	flags.StringVarP(&opts.EndpointTag, "endpoint", "e", "", "endpoint tag to use when multiple endpoints share the same host")
	flags.IntVarP(&opts.EndpointIndex, "index", "i", 0, "endpoint index (1-based) to use when multiple endpoints share the same host")
	flags.Lookup("tunnel").NoOptDefVal = tunnelConfigSentinel
	return cmd
}

func runPingCommand(ctx context.Context, cfg config.Config, opts pingCommandOptions) int {
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		fmt.Fprintln(os.Stderr, "xp2p ping: host is required")
		return 2
	}
	switch strings.ToLower(strings.TrimSpace(opts.Protocol)) {
	case "", "tcp", "https", "udp":
	default:
		fmt.Fprintf(os.Stderr, "xp2p ping: invalid --proto value %q (expected tcp, https or udp)\n", opts.Protocol)
		return 2
	}

	autoTunnel := strings.TrimSpace(opts.TunnelEndpoint) == tunnelConfigSentinel
	var clientSocksAddr string
	var serverSocksAddr string

	communicationPath, err := tunnel.NormalizeCommunicationPath(opts.Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
		return 2
	}

	pingOpts := ping.Options{
		Count:         opts.Count,
		Timeout:       time.Duration(opts.TimeoutSec) * time.Second,
		Port:          opts.Port,
		User:          cfg.Client.User,
		Credential:    cfg.Client.Password,
		ServerName:    cfg.Client.ServerName,
		AllowInsecure: cfg.Client.AllowInsecure,
		Continuous:    opts.Continuous,
		UDP:           strings.EqualFold(strings.TrimSpace(opts.Protocol), "udp"),

		CommunicationPath: communicationPath,
	}

	var socksAddr string
	if autoTunnel {
		clientSocksAddr, serverSocksAddr, err = detectSocksProxies(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
			return 2
		}
		socksAddr, err = resolveAutoSocks(false, clientSocksAddr, serverSocksAddr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
			return 2
		}
	} else {
		socksAddr, err = resolveSocksAddress(cfg, opts.TunnelEndpoint)
		if err != nil {
			fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
			return 2
		}
	}

	hasEndpointSelector := strings.TrimSpace(opts.EndpointTag) != "" || opts.EndpointIndex > 0
	if socksAddr == "" && hasEndpointSelector {
		fmt.Fprintln(os.Stderr, "xp2p ping: --endpoint/--index requires --tunnel")
		return 2
	}
	if socksAddr != "" {
		markerTarget, markerPort, markerErr := client.ResolveMarkerTarget(cfg.Client.InstallDir, host, opts.EndpointTag, opts.EndpointIndex)
		useMarker := markerErr == nil
		usedServerMarker := false
		if markerErr != nil && hasEndpointSelector {
			if errors.Is(markerErr, client.ErrClientEndpointsMissing) || errors.Is(markerErr, client.ErrClientEndpointNotFound) {
				markerTarget, markerPort, markerErr = server.ResolveServerMarkerTarget(cfg.Server.InstallDir, opts.EndpointTag, opts.EndpointIndex)
				useMarker = markerErr == nil
				usedServerMarker = markerErr == nil
			}
		} else if markerErr != nil && !hasEndpointSelector {
			if errors.Is(markerErr, client.ErrClientEndpointsMissing) || errors.Is(markerErr, client.ErrClientEndpointNotFound) {
				markerTarget, markerPort, markerErr = server.ResolveServerMarkerTarget(cfg.Server.InstallDir, host, 0)
				useMarker = markerErr == nil
				usedServerMarker = markerErr == nil
				if markerErr != nil && isIgnorableServerResolveError(markerErr) {
					markerErr = nil
				}
			}
		}
		if markerErr != nil {
			fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", markerErr)
			return 2
		}
		if useMarker {
			if !usedServerMarker {
				tlsSettings, nameErr := client.ResolveMarkerTLS(cfg.Client.InstallDir, opts.Host, opts.EndpointTag, opts.EndpointIndex)
				if nameErr != nil {
					fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", nameErr)
					return 2
				}
				pingOpts.ServerName = tlsSettings.ServerName
				pingOpts.AllowInsecure = tlsSettings.AllowInsecure
				pingOpts.PinnedPeerCertSHA256 = tlsSettings.PinnedPeerCertSHA256
				pingOpts.User = tlsSettings.User
				pingOpts.Credential = tlsSettings.Credential
				if communicationPath == "" {
					pingOpts.CommunicationPath = tlsSettings.CommunicationPath
				}
			}
			host = markerTarget
			pingOpts.Port = markerPort
		}
		if autoTunnel && usedServerMarker {
			socksAddr, err = resolveAutoSocks(true, clientSocksAddr, serverSocksAddr)
			if err != nil {
				fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
				return 2
			}
		}
		pingOpts.SocksProxy = socksAddr
		if pingOpts.PinnedPeerCertSHA256 == "" && !pingOpts.AllowInsecure {
			pingOpts.AllowInsecure = true
		}
		if strings.TrimSpace(pingOpts.User) == "" || strings.TrimSpace(pingOpts.Credential) == "" {
			if tlsSettings, tlsErr := client.ResolveMarkerTLS(cfg.Client.InstallDir, host, opts.EndpointTag, opts.EndpointIndex); tlsErr == nil {
				pingOpts.User = tlsSettings.User
				pingOpts.Credential = tlsSettings.Credential
			} else if tlsSettings, tlsErr := client.ResolveDefaultMarkerTLS(cfg.Client.InstallDir); tlsErr == nil {
				pingOpts.User = tlsSettings.User
				pingOpts.Credential = tlsSettings.Credential
			}
		}
	} else {
		pingOpts.SocksProxy = ""
	}
	if pingOpts.PinnedPeerCertSHA256 == "" && !pingOpts.AllowInsecure {
		if tlsSettings, tlsErr := client.ResolveMarkerTLS(cfg.Client.InstallDir, host, opts.EndpointTag, opts.EndpointIndex); tlsErr == nil {
			pingOpts.ServerName = tlsSettings.ServerName
			pingOpts.AllowInsecure = tlsSettings.AllowInsecure
			pingOpts.PinnedPeerCertSHA256 = tlsSettings.PinnedPeerCertSHA256
			pingOpts.User = tlsSettings.User
			pingOpts.Credential = tlsSettings.Credential
		} else {
			pingOpts.AllowInsecure = true
		}
	}
	if strings.TrimSpace(pingOpts.User) == "" || strings.TrimSpace(pingOpts.Credential) == "" {
		if tlsSettings, tlsErr := client.ResolveMarkerTLS(cfg.Client.InstallDir, host, opts.EndpointTag, opts.EndpointIndex); tlsErr == nil {
			pingOpts.User = tlsSettings.User
			pingOpts.Credential = tlsSettings.Credential
		} else if tlsSettings, tlsErr := client.ResolveDefaultMarkerTLS(cfg.Client.InstallDir); tlsErr == nil {
			pingOpts.User = tlsSettings.User
			pingOpts.Credential = tlsSettings.Credential
		} else if user, credential, authErr := server.ResolveDefaultClientControlAuth(); authErr == nil {
			pingOpts.User = user
			pingOpts.Credential = credential
		}
	}

	if err := ping.Run(ctx, host, pingOpts); err != nil {
		fmt.Fprintf(os.Stderr, "xp2p ping: %v\n", err)
		return 1
	}
	return 0
}
