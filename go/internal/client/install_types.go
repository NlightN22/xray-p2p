package client

import (
	"errors"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

// DefaultClientConfigDir is the default directory name for client configuration files.
const DefaultClientConfigDir = layout.ClientConfigDir

// ErrUnsupported indicates that the requested operation is not supported on this platform.
var ErrUnsupported = errors.New("client installation is not supported on this platform")

// ErrServiceUnsupported indicates that service mode is unavailable on this platform.
var ErrServiceUnsupported = errors.New("client service is not supported on this platform")

// InstallOptions describes how the client-side components should be provisioned.
type InstallOptions struct {
	InstallDir            string
	ConfigDir             string
	ServerAddress         string
	ServerPort            string
	User                  string
	Password              string
	ServerName            string
	ALPN                  []string
	AllowInsecure         bool
	PinnedPeerCertSHA256  string
	VerifyPeerCertByName  string
	Profile               string
	Protocol              string
	Transport             string
	Security              string
	Flow                  string
	XHTTP                 *tunnel.XHTTPConfig
	HeartbeatMode         string
	AllowInsecureOverride bool
	Force                 bool
	TunEnabled            bool
	TunEnabledSet         bool
	TunName               string
	TunMTU                int
	TunAddr               string
	TunMode               string
	TunModeSet            bool
	// Zero values mean the default communication port and no path.
	CommunicationPort int
	CommunicationPath string
}

// RunOptions controls execution of the xray-core client process.
type RunOptions struct {
	InstallDir        string
	ConfigDir         string
	Heartbeat         HeartbeatOptions
	TunEnabled        bool
	TunName           string
	TunMTU            int
	TunAddr           string
	TunMode           string
	RouteTable        string
	PolicyPriority    int
	DNSServers        []string
	FullTunnelVerbose bool
	FullTunnelTag     string
}

// ServiceOptions controls execution of the managed client service.
type ServiceOptions struct {
	InstallDir        string
	ConfigDir         string
	Heartbeat         HeartbeatOptions
	DiagPort          string
	MaxRestarts       int
	RestartDelay      time.Duration
	TunEnabled        bool
	TunName           string
	TunMTU            int
	TunAddr           string
	TunMode           string
	RouteTable        string
	PolicyPriority    int
	DNSServers        []string
	FullTunnelVerbose bool
	FullTunnelTag     string
}

// HeartbeatOptions controls background telemetry probes.
type HeartbeatOptions struct {
	Enabled      bool
	Interval     time.Duration
	Timeout      time.Duration
	Port         string
	SocksAddress string
}

// RemoveOptions controls removal of the client-side components.
type RemoveOptions struct {
	InstallDir    string
	ConfigDir     string
	KeepFiles     bool
	IgnoreMissing bool
	TunName       string
}
