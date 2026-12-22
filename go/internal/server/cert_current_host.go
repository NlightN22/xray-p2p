//go:build windows || linux

package server

import "strings"

// CurrentCertificateHost returns the host of the installed certificate, which
// is the one given at install, or an empty string.
func CurrentCertificateHost() string {
	if !defaultTLSConfigured() {
		return ""
	}
	hosts, err := resolveLinkHostFromCertificate(defaultCertPath())
	if err != nil || len(hosts) == 0 || validateCertificateHost(hosts[0]) != nil {
		return ""
	}
	return strings.TrimSpace(hosts[0])
}
