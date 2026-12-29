package nethttp

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
)

// TunnelTLS prepares TLS settings for a probe that travels through the tunnel to
// a marker address. It sends no SNI: a hub sniffs the name and its domain rules
// would route the probe away from the hub itself. The certificate is still
// verified against the configured server name.
func TunnelTLS(cfg *tls.Config) *tls.Config {
	name := cfg.ServerName
	if name == "" {
		return cfg
	}
	cfg.ServerName = ""
	if cfg.InsecureSkipVerify {
		return cfg
	}
	roots := cfg.RootCAs
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errors.New("peer certificate is missing")
		}
		opts := x509.VerifyOptions{DNSName: name, Roots: roots, Intermediates: x509.NewCertPool()}
		for _, cert := range state.PeerCertificates[1:] {
			opts.Intermediates.AddCert(cert)
		}
		_, err := state.PeerCertificates[0].Verify(opts)
		return err
	}
	return cfg
}
