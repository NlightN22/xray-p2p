package server

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

// Communication describes where clients reach the control endpoint.
type Communication struct {
	Port int
	Path string
}

// CommunicationRequest holds explicit values; empty fields are not set.
// Path "/" requests no path.
type CommunicationRequest struct {
	Port string
	Path string
}

// CurrentCommunication reads the configured values.
func CurrentCommunication(cfg config.ServerConfig) (Communication, error) {
	port := parsePortOrDefault(cfg.Port, tunnel.DefaultCommunicationPort)
	path, err := tunnel.NormalizeCommunicationPath(cfg.CommunicationPath)
	if err != nil {
		return Communication{}, err
	}
	return Communication{Port: port, Path: path}, nil
}

func parseCommunicationRequest(base Communication, req CommunicationRequest) (Communication, error) {
	if raw := strings.TrimSpace(req.Port); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			return Communication{}, fmt.Errorf("invalid communication port %q", raw)
		}
		base.Port = port
	}
	if strings.TrimSpace(req.Path) != "" {
		path, err := tunnel.NormalizeCommunicationPath(req.Path)
		if err != nil {
			return Communication{}, err
		}
		base.Path = path
	}
	return base, nil
}

// RandomCommunication proposes values outside the tunnel port.
func RandomCommunication(cfg config.ServerConfig) (CommunicationRequest, error) {
	port, err := identity.NewCommunicationPort(parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort))
	if err != nil {
		return CommunicationRequest{}, err
	}
	path, err := identity.NewCommunicationPath()
	if err != nil {
		return CommunicationRequest{}, err
	}
	return CommunicationRequest{Port: strconv.Itoa(port), Path: path}, nil
}

// InitCommunication picks random values for a new installation unless given.
func InitCommunication(cfg config.ServerConfig, req CommunicationRequest) (Communication, error) {
	value, err := CurrentCommunication(cfg)
	if err != nil {
		return Communication{}, err
	}
	trojanPort := parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort)
	if strings.TrimSpace(req.Port) == "" && value.Port == tunnel.DefaultCommunicationPort {
		if value.Port, err = identity.NewCommunicationPort(trojanPort); err != nil {
			return Communication{}, err
		}
	}
	if strings.TrimSpace(req.Path) == "" && value.Path == "" {
		if value.Path, err = identity.NewCommunicationPath(); err != nil {
			return Communication{}, err
		}
	}
	if value, err = parseCommunicationRequest(value, req); err != nil {
		return Communication{}, err
	}
	if value.Port == trojanPort {
		return Communication{}, fmt.Errorf("communication port %d is used by the tunnel", value.Port)
	}
	return value, persistCommunication(config.ServerCommunication{Port: strconv.Itoa(value.Port), Path: value.Path})
}

// ChangeCommunication moves an installation; the old values stay served until retired.
func ChangeCommunication(cfg config.ServerConfig, req CommunicationRequest) (Communication, error) {
	current, err := CurrentCommunication(cfg)
	if err != nil {
		return Communication{}, err
	}
	value, err := parseCommunicationRequest(current, req)
	if err != nil {
		return Communication{}, err
	}
	if value == current {
		return current, nil
	}
	if strings.TrimSpace(cfg.PreviousCommunicationPort) != "" {
		return Communication{}, errors.New("previous communication values are still served; run server communication retire first")
	}
	if value.Port == parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort) {
		return Communication{}, fmt.Errorf("communication port %d is used by the tunnel", value.Port)
	}
	return value, persistCommunication(config.ServerCommunication{
		Port: strconv.Itoa(value.Port), Path: value.Path,
		PreviousPort: strconv.Itoa(current.Port), PreviousPath: current.Path,
	})
}

// RetirePreviousCommunication stops serving the values used before the last change.
func RetirePreviousCommunication(cfg config.ServerConfig) error {
	current, err := CurrentCommunication(cfg)
	if err != nil {
		return err
	}
	return persistCommunication(config.ServerCommunication{Port: strconv.Itoa(current.Port), Path: current.Path})
}

func persistCommunication(value config.ServerCommunication) error {
	if err := config.UpdateServerCommunication(value); err != nil {
		return err
	}
	req, err := apply.NewRequest(apply.RoleServer)
	if err != nil {
		return err
	}
	if err := apply.WriteRequest(config.ApplyRequestPath(), req, config.AuditLogPath()); err != nil {
		return err
	}
	logging.Debug("communication settings saved", "port", value.Port, "path", value.Path)
	return nil
}

// linkWithCommunication adds non-default values to a generated connection link.
func linkWithCommunication(raw string, value Communication) (string, error) {
	if port, path := tunnel.NormalizeCommunication(value.Port, value.Path); port == 0 && path == "" {
		return raw, nil
	}
	link, err := tunnel.ParseLink(raw)
	if err != nil {
		return "", err
	}
	link.Endpoint.CommunicationPort, link.Endpoint.CommunicationPath = value.Port, value.Path
	return tunnel.RenderLink(link)
}
