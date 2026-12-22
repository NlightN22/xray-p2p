package controlplane

import (
	"net/http"
	"strings"

	ownedhttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

// Requests are signed with the unprefixed path: the prefix is added on send
// and removed before verification.

type prefixedClient struct {
	ownedhttp.OwnedClient
	prefix string
}

// WithPrefix sends every request below the communication path.
func WithPrefix(client ownedhttp.OwnedClient, prefix string) ownedhttp.OwnedClient {
	if prefix == "" {
		return client
	}
	return prefixedClient{OwnedClient: client, prefix: prefix}
}

func (c prefixedClient) Do(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Path = c.prefix + clone.URL.Path
	clone.URL.RawPath = ""
	return c.OwnedClient.Do(clone)
}

// PrefixHandler serves next only below one of the accepted prefixes; "" accepts
// unprefixed paths. HA peer routes are authenticated separately and stay as is.
func PrefixHandler(next http.Handler, accepted func() []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/control/v1/ha/") {
			next.ServeHTTP(w, r)
			return
		}
		unprefixed := false
		for _, prefix := range accepted() {
			if prefix == "" {
				unprefixed = true
				continue
			}
			if rest, ok := strings.CutPrefix(r.URL.Path, prefix); ok && strings.HasPrefix(rest, "/control/") {
				clone := r.Clone(r.Context())
				clone.URL.Path, clone.URL.RawPath = rest, ""
				next.ServeHTTP(w, clone)
				return
			}
		}
		if unprefixed {
			next.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
