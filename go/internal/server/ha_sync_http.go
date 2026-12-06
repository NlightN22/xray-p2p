package server

import (
	"crypto/tls"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

// A commit includes runtime verification and persistence, rather than just an HTTP read.
const haSyncRequestTimeout = 20 * time.Second

func newHASyncHTTPClient(tlsConfig *tls.Config) nethttp.OwnedClient {
	return nethttp.NewClient(nethttp.ClientOptions{
		TLSConfig:             tlsConfig,
		Timeout:               haSyncRequestTimeout,
		ResponseHeaderTimeout: haSyncRequestTimeout,
	})
}
