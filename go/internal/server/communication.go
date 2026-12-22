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

var errPreviousStillServed = errors.New("previous communication values are still served; run server communication retire first")

func errCommunicationPortBusy(port int) error {
	return fmt.Errorf("communication port %d is already in use (TCP or UDP); free it or choose another one", port)
}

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
	port, err := newCommunicationPort(cfg)
	if err != nil {
		return CommunicationRequest{}, err
	}
	path, err := identity.NewCommunicationPath()
	if err != nil {
		return CommunicationRequest{}, err
	}
	return CommunicationRequest{Port: strconv.Itoa(port), Path: path}, nil
}

// PlanCommunication resolves the values an install or deploy will persist and
// fails before anything is changed when they cannot be served.
func PlanCommunication(cfg config.ServerConfig, req CommunicationRequest, installed bool) (CommunicationRequest, error) {
	current, err := CurrentCommunication(cfg)
	if err != nil {
		return CommunicationRequest{}, err
	}
	value, err := parseCommunicationRequest(current, req)
	if err != nil {
		return CommunicationRequest{}, err
	}
	randomPort := false
	if !installed {
		if strings.TrimSpace(req.Port) == "" && value.Port == tunnel.DefaultCommunicationPort {
			if value.Port, err = newCommunicationPort(cfg); err != nil {
				return CommunicationRequest{}, err
			}
			randomPort = true
		}
		if strings.TrimSpace(req.Path) == "" && value.Path == "" {
			if value.Path, err = identity.NewCommunicationPath(); err != nil {
				return CommunicationRequest{}, err
			}
		}
	}
	if value.Port == parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort) {
		return CommunicationRequest{}, fmt.Errorf("communication port %d is used by the tunnel", value.Port)
	}
	if installed && value != current && strings.TrimSpace(cfg.PreviousCommunicationPort) != "" {
		return CommunicationRequest{}, errPreviousStillServed
	}
	// A reinstall that keeps its port without asking for one is not probed.
	kept := installed && strings.TrimSpace(req.Port) == "" && value.Port == current.Port
	if !randomPort && !kept && !communicationPortFree(value.Port) && !(installed && heldByOwnServer(cfg, current, value.Port)) {
		return CommunicationRequest{}, errCommunicationPortBusy(value.Port)
	}
	if value.Path == "" {
		value.Path = "/"
	}
	return CommunicationRequest{Port: strconv.Itoa(value.Port), Path: value.Path}, nil
}

// InitCommunication picks random values for a new installation unless given.
func InitCommunication(cfg config.ServerConfig, req CommunicationRequest) (Communication, error) {
	value, err := CurrentCommunication(cfg)
	if err != nil {
		return Communication{}, err
	}
	trojanPort := parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort)
	if strings.TrimSpace(req.Port) == "" && value.Port == tunnel.DefaultCommunicationPort {
		if value.Port, err = newCommunicationPort(cfg); err != nil {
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
		return Communication{}, errPreviousStillServed
	}
	if value.Port == parsePortOrDefault(cfg.TrojanPort, DefaultTrojanPort) {
		return Communication{}, fmt.Errorf("communication port %d is used by the tunnel", value.Port)
	}
	if value.Port != current.Port && !communicationPortFree(value.Port) {
		return Communication{}, errCommunicationPortBusy(value.Port)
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
