package clientcmd

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	clishared "github.com/NlightN22/xray-p2p/go/internal/cli/common"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/netutil"
)

func parseDeployFlags(cfg config.Config, args []string) (deployOptions, error) {
	fs := flag.NewFlagSet("xp2p client deploy", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	hostFlag := fs.String("host", "", "deploy host name or address")
	deployPort := fs.String("port", "62025", "deploy port")
	installDir := fs.String("install-dir", "", "server install directory override")
	profile := fs.String("profile", "", "server tunnel profile")
	profileShort := fs.String("r", "", "server tunnel profile")
	trojanUser := fs.String("user", "", "user identifier (email)")
	trojanPassword := fs.String("password", "", "user password (auto-generated when omitted)")
	trojanPort := fs.String("trojan-port", "", "service port")
	modeFlag := fs.String("mode", "", "target client mode (proxy or tun; also supports tun:split or tun:full)")
	tunMode := fs.String("tun-mode", "", "TUN routing mode (split or full)")
	force := fs.Bool("force", false, "allow changing existing tun mode")
	communicationPort := fs.String("communication-port", "", "communication port")
	communicationPath := fs.String("communication-path", "", "communication URL path")

	if err := fs.Parse(args); err != nil {
		return deployOptions{}, err
	}
	if fs.NArg() > 0 {
		return deployOptions{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}

	host := strings.TrimSpace(*hostFlag)
	if host == "" || strings.HasPrefix(host, "-") {
		return deployOptions{}, fmt.Errorf("--host is required")
	}
	if err := netutil.ValidateHost(host); err != nil {
		return deployOptions{}, fmt.Errorf("--host: %v", err)
	}

	serverHostValue := firstNonEmpty(cfg.Server.Host, host)
	serverPortValue := normalizeServerPort(cfg, *trojanPort)

	userValue := strings.TrimSpace(firstNonEmpty(*trojanUser, cfg.Client.User))
	if userValue == "" {
		userValue = fmt.Sprintf("deploy-%d@local", time.Now().Unix())
	}

	installDirSet := false
	profileSet := false
	profileShortSet := false
	tunModeSet := false
	modeSet := false
	fs.Visit(func(flag *flag.Flag) {
		if flag.Name == "install-dir" {
			installDirSet = true
		}
		if flag.Name == "profile" {
			profileSet = true
		}
		if flag.Name == "r" {
			profileShortSet = true
		}
		if flag.Name == "mode" {
			modeSet = true
		}
		if flag.Name == "tun-mode" {
			tunModeSet = true
		}
	})

	profileValue := strings.TrimSpace(*profile)
	profileShortValue := strings.TrimSpace(*profileShort)
	if profileSet && profileShortSet && !strings.EqualFold(profileValue, profileShortValue) {
		return deployOptions{}, fmt.Errorf("--profile conflicts with -r")
	}
	if profileShortSet {
		profileValue = profileShortValue
	}
	profileDefaults, err := normalizeProfileSelection(profileValue)
	if err != nil {
		return deployOptions{}, err
	}

	passwordValue := strings.TrimSpace(*trojanPassword)
	if passwordValue == "" {
		passwordValue = strings.TrimSpace(cfg.Client.Password)
	}
	if passwordValue == "" && userValue != "" {
		gen, err := generateDeployPassword(profileDefaults.Profile)
		if err != nil {
			return deployOptions{}, fmt.Errorf("generate password: %w", err)
		}
		passwordValue = gen
	}
	if err := clishared.ValidateRFC3986Unreserved(passwordValue); err != nil {
		return deployOptions{}, fmt.Errorf("invalid password: %w", err)
	}
	if err := validateProfileCredential(profileDefaults.Profile, passwordValue); err != nil {
		return deployOptions{}, fmt.Errorf("invalid password for profile %q: %w", profileDefaults.Profile, err)
	}

	mode, err := parseTargetClientMode(*modeFlag)
	if err != nil {
		return deployOptions{}, fmt.Errorf("--mode: %w", err)
	}
	if modeSet && !mode.set {
		return deployOptions{}, fmt.Errorf("--mode must be proxy or tun")
	}
	if mode.set && !mode.tunEnabled && tunModeSet {
		return deployOptions{}, fmt.Errorf("--tun-mode is only valid with --mode tun")
	}
	if mode.tunModeSet && tunModeSet {
		return deployOptions{}, fmt.Errorf("--tun-mode conflicts with --mode tun:...")
	}

	tunModeValue, tunModeValueSet, err := normalizeTunModeFlag("--tun-mode", *tunMode, tunModeSet)
	if err != nil {
		return deployOptions{}, err
	}
	if mode.tunModeSet {
		tunModeValue = mode.tunMode
		tunModeValueSet = true
	}

	return deployOptions{
		manifest: manifestOptions{
			remoteHost:     host,
			installDir:     strings.TrimSpace(*installDir),
			installDirSet:  installDirSet,
			profile:        profileDefaults.Profile,
			trojanPort:     serverPortValue,
			trojanUser:     strings.TrimSpace(userValue),
			trojanPassword: strings.TrimSpace(passwordValue),
			mode:           mode,
			tunMode:        tunModeValue,
			tunModeSet:     tunModeValueSet,
			force:          *force,

			communicationPort: strings.TrimSpace(*communicationPort),
			communicationPath: strings.TrimSpace(*communicationPath),
		},
		runtime: runtimeOptions{
			remoteHost: host,
			deployPort: strings.TrimSpace(*deployPort),
			serverHost: serverHostValue,
		},
	}, nil
}
