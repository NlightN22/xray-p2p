//go:build windows || linux

package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
	"github.com/NlightN22/xray-p2p/go/internal/xraylive"
)

const certificateVerifyTimeout = 10 * time.Second

// applyCertificate installs the files and, on a running server, makes the
// tunnel serve them at once. A stopped server only stages them.
func applyCertificate(ctx context.Context, state certificateState) error {
	return apply.WithRoleLock(ctx, config.StateRoot(), apply.RoleServer, func() error {
		liveDir, err := config.LiveRoleDir(apply.RoleServer)
		if err != nil {
			return err
		}
		running, err := serverRuntimeRunning(ctx, liveDir)
		if err != nil {
			return err
		}
		lkgDir, err := config.PreviousRoleDir(apply.RoleServer)
		if err != nil {
			return err
		}
		if !running || state.certSource == CertificateSourceWinStore {
			if err := provisionCertificateFiles(state); err != nil {
				return err
			}
			return writeServerApplyRequest()
		}
		restore, err := backupFiles(state.certDest, state.keyDest)
		if err != nil {
			return err
		}
		if err := provisionCertificateFiles(state); err != nil {
			if errors.Is(err, ErrCertificateConfigured) {
				return err
			}
			return errors.Join(err, restore())
		}
		doc, err := loadServerStateDoc(pendingConfigPath())
		if err != nil {
			return errors.Join(err, restore())
		}
		artifacts, err := compileServerRuntimeCandidateDoc(doc)
		if err != nil {
			return errors.Join(err, restore())
		}
		result, err := xraylive.ReloadCertificate(ctx, xraylive.Options{
			Role:        apply.RoleServer,
			RequestPath: config.ApplyRequestPath(),
			ErrorPath:   config.ApplyErrorPath(),
			AuditPath:   config.AuditLogPath(),
			LiveDir:     liveDir,
			PreviousDir: lkgDir,
		}, xraylive.CertificateReload{
			CertificateFile: state.certDest,
			Artifacts:       artifacts,
			Restore:         restore,
			Verify: func(ctx context.Context, inbounds []map[string]any) error {
				return verifyServedCertificate(ctx, inbounds, state.certDest)
			},
		})
		if err != nil {
			return fmt.Errorf("apply certificate to the running server: %w", err)
		}
		if result == xraylive.RuntimeApplyServiceLayerRequired {
			return writeServerApplyRequest()
		}
		return nil
	})
}

// serverRuntimeRunning reports whether changes must reach a running xray. A
// server that should run but has no reachable API is an error.
func serverRuntimeRunning(ctx context.Context, liveDir string) (bool, error) {
	if !serverLiveRuntimeAvailable(liveDir) {
		return false, nil
	}
	data, err := os.ReadFile(filepath.Join(liveDir, layout.XrayConfigFileName))
	if err != nil {
		return false, fmt.Errorf("read live xray config: %w", err)
	}
	address, err := xrayapi.APIListenFromConfig(data)
	if err == nil && address == "" {
		err = errors.New("xray API listen address is empty")
	}
	if err == nil {
		var client *xrayapi.Client
		if client, err = xrayapi.Dial(ctx, address, 2*time.Second); err == nil {
			return true, client.Close()
		}
	}
	if stopped, _ := serviceStopped(ctx, "server"); stopped {
		return false, nil
	}
	return false, fmt.Errorf("server is running but its xray API is unavailable: %w", err)
}

// backupFiles returns a function that puts the files back as they are now.
func backupFiles(paths ...string) (func() error, error) {
	saved := make(map[string][]byte, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("back up %s: %w", path, err)
		}
		if err != nil {
			data = nil
		}
		saved[path] = data
	}
	return func() error {
		var result error
		for path, data := range saved {
			if data == nil {
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					result = errors.Join(result, err)
				}
				continue
			}
			result = errors.Join(result, os.WriteFile(path, data, 0o600))
		}
		return result
	}, nil
}

// verifyServedCertificate handshakes with every replaced inbound.
func verifyServedCertificate(ctx context.Context, inbounds []map[string]any, certPath string) error {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("read certificate: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return errors.New("certificate is not PEM encoded")
	}
	ctx, cancel := context.WithTimeout(ctx, certificateVerifyTimeout)
	defer cancel()
	for _, inbound := range inbounds {
		address := inboundDialAddress(inbound)
		for {
			err := handshakeCertificate(ctx, address, block.Bytes)
			if err == nil {
				break
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s does not serve the new certificate: %w", address, err)
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
	return nil
}

func inboundDialAddress(inbound map[string]any) string {
	host, _ := inbound["listen"].(string)
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	port := fmt.Sprint(inbound["port"])
	if number, ok := inbound["port"].(float64); ok {
		port = strconv.Itoa(int(number))
	}
	return net.JoinHostPort(host, port)
}

func handshakeCertificate(ctx context.Context, address string, want []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var served *x509.Certificate
	dialer := tls.Dialer{Config: &tls.Config{
		InsecureSkipVerify: true, // The leaf is compared byte for byte below.
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) > 0 {
				served = state.PeerCertificates[0]
			}
			return nil
		},
	}}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	_ = conn.Close()
	if served == nil || !bytes.Equal(served.Raw, want) {
		return errors.New("another certificate is served")
	}
	return nil
}
