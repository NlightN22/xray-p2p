package server

import (
	"crypto/tls"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

// reloadingCertificate loads the pair again after either file changes, so that
// "server cert set" takes effect on a running listener. A pair that cannot be
// loaded, for example while it is being written, keeps the previous one.
func reloadingCertificate(certPath, keyPath string) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var mu sync.Mutex
	var cached *tls.Certificate
	var seen [2]time.Time
	return func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		var modified [2]time.Time
		for index, path := range []string{certPath, keyPath} {
			if info, err := os.Stat(path); err == nil {
				modified[index] = info.ModTime()
			}
		}
		if cached != nil && modified == seen {
			return cached, nil
		}
		pair, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			if cached == nil {
				return nil, fmt.Errorf("load certificate: %w", err)
			}
			logging.Warn("certificate reload failed; serving the previous one", "err", err)
			return cached, nil
		}
		cached, seen = &pair, modified
		return cached, nil
	}
}
