package server

import (
	"context"
	"crypto/tls"
	"strconv"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	xnethttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
	"github.com/NlightN22/xray-p2p/go/internal/subscriptionpage"
)

// startSubscriptionServer serves subscription URLs on the port of the Live
// runtime and listens on nothing while the feature is disabled.
func startSubscriptionServer(ctx context.Context, load controlplane.RuntimeLoader, certPath, keyPath string, interval time.Duration) *BackgroundServer {
	listener := followPorts(ctx, "subscription", false, func() []string {
		rt, err := load()
		if err != nil || rt.Subscriptions == nil || rt.Subscriptions.Port <= 0 {
			return nil
		}
		return []string{strconv.Itoa(rt.Subscriptions.Port)}
	})
	handler := subscriptionpage.NewHandler(func() (*controlplane.SubscriptionAccess, error) {
		rt, err := load()
		if err != nil {
			return nil, err
		}
		return rt.Subscriptions, nil
	})
	srv := xnethttp.NewServer(handler, xnethttp.ServerOptions{})
	srv.TLSConfig = &tls.Config{GetCertificate: reloadingCertificate(certPath, keyPath), MinVersion: tls.VersionTLS12}
	return startOwnedHTTPServer(ctx, listener, srv, "", "", "subscription server", interval)
}

// ownedCloser stops an auxiliary server together with its owner.
type ownedCloser struct{ server *BackgroundServer }

func (c ownedCloser) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), xnethttp.DefaultServerShutdownTimeout)
	defer cancel()
	return c.server.Stop(ctx)
}
