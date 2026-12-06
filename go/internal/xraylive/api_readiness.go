package xraylive

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

// Live artifacts can be published before a service-started Xray opens its API.
const runtimeAPIStartupTimeout = 30 * time.Second

// WaitForPendingAPI must run outside the role lock: service bootstrap needs
// that lock to publish Live before starting the API listener.
func WaitForPendingAPI(ctx context.Context, requestPath, errorPath, role, liveDir string) error {
	_, pending, err := readMatchingRequest(requestPath, errorPath, role)
	if err != nil || !pending {
		return err
	}
	data, err := os.ReadFile(filepath.Join(liveDir, layout.XrayConfigFileName))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	address, err := xrayapi.APIListenFromConfig(data)
	if err != nil || address == "" {
		return err
	}
	client, err := dialRuntimeAPI(ctx, address)
	if err != nil {
		return err
	}
	return client.Close()
}

func dialRuntimeAPI(ctx context.Context, address string) (*xrayapi.Client, error) {
	client, err := xrayapi.Dial(ctx, address, runtimeAPIStartupTimeout)
	if err != nil {
		return nil, fmt.Errorf("wait for runtime API at %s: %w", address, err)
	}
	return client, nil
}
