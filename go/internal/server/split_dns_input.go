package server

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

// splitDNSScope is what the DNS section needs to know about the compiled server.
type splitDNSScope struct {
	inboundTag, directTag string
	reverseTags           []string
	// afterSystem snippets keep precedence over the DNS rules.
	afterSystem []any
	users       []trojanClient
}

type dnsResolver struct {
	address string
	port    int
}

func (r dnsResolver) portOr53() int {
	if r.port == 0 {
		return 53
	}
	return r.port
}

func (r dnsResolver) entry() any {
	if r.port == 0 {
		return r.address
	}
	return map[string]any{"address": r.address, "port": r.port}
}

// publicResolvers accepts addresses only: queries are sent to them as they are.
func publicResolvers(values []string) ([]dnsResolver, error) {
	out := make([]dnsResolver, 0, len(values))
	for _, value := range values {
		address, port, err := dnsEndpoint(value)
		if err != nil {
			return nil, fmt.Errorf("server.dns: %w", err)
		}
		out = append(out, dnsResolver{address: address, port: port})
	}
	return out, nil
}

// dnsDomains matches a bare name together with its subdomains. Wildcard and dot
// forms are reduced to it, or they would silently never match.
func dnsDomains(values []string) ([]any, error) {
	var out []any
	for _, value := range values {
		value = strings.TrimSpace(value)
		if !strings.Contains(value, ":") {
			value = strings.ToLower(strings.Trim(strings.TrimPrefix(value, "*."), "."))
			if value == "" || strings.ContainsAny(value, "*/ ") {
				return nil, fmt.Errorf("invalid domain %q", value)
			}
			value = "domain:" + value
		}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil, errors.New("no domains")
	}
	return out, nil
}

// dnsUsers lists every identity a listed user connects with, including the one
// used while its credential rotates.
func dnsUsers(labels []string, users []trojanClient) []any {
	var out []any
	for _, label := range labels {
		label = strings.TrimSpace(label)
		found := false
		for _, user := range users {
			if strings.EqualFold(user.Email, label) {
				label, found = user.Email, true
				break
			}
		}
		if !found {
			logging.Warn("split DNS user is not an active user", "user", label)
		}
		for _, identity := range []string{label, previousCredentialEmail(trojanClient{Email: label})} {
			if identity != "" {
				out = append(out, identity)
			}
		}
	}
	// A list that names nobody must not turn into "everybody".
	if len(out) == 0 {
		out = append(out, "nobody")
	}
	return out
}

// insertAfter places rules behind the last anchor rule, or first without one.
func insertAfter(rules, anchor, added []any) []any {
	at := 0
	if len(anchor) > 0 {
		for index, rule := range rules {
			if reflect.DeepEqual(rule, anchor[len(anchor)-1]) {
				at = index + 1
				break
			}
		}
	}
	out := make([]any, 0, len(rules)+len(added))
	out = append(append(out, rules[:at]...), added...)
	return append(out, rules[at:]...)
}
