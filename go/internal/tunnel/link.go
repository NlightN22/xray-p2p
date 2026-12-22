package tunnel

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

type Link struct {
	Endpoint Endpoint
	User     User
	Unknown  url.Values
}

func ParseLink(raw string) (Link, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Link{}, fmt.Errorf("parse connection link: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "trojan":
		return parseTrojan(u)
	case "vless":
		return parseVLESS(u)
	default:
		return Link{}, fmt.Errorf("unsupported connection link scheme %q", u.Scheme)
	}
}

func RenderLink(link Link) (string, error) {
	endpoint, err := normalizeLinkEndpoint(link.Endpoint)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(ActiveCredential(link.User)) == "" {
		return "", fmt.Errorf("connection credential is required")
	}
	if strings.TrimSpace(endpoint.Host) == "" || endpoint.Port < 1 || endpoint.Port > 65535 {
		return "", fmt.Errorf("connection host and port are required")
	}
	if strings.EqualFold(endpoint.Protocol, "trojan") {
		return renderTrojan(endpoint, link.User, link.Unknown), nil
	}
	return renderVLESS(endpoint, link.User, link.Unknown), nil
}

func normalizeLinkEndpoint(endpoint Endpoint) (Endpoint, error) {
	if strings.EqualFold(strings.TrimSpace(endpoint.Protocol), "trojan") && strings.EqualFold(strings.TrimSpace(endpoint.Security), "none") {
		defaults, err := DefaultProfile(ProfileTrojanTLS)
		if err != nil {
			return Endpoint{}, err
		}
		if strings.TrimSpace(endpoint.Transport) == "" {
			endpoint.Transport = defaults.Transport
		}
		endpoint.Profile = defaults.Profile
		if !strings.EqualFold(strings.TrimSpace(endpoint.Transport), defaults.Transport) {
			return Endpoint{}, fmt.Errorf("profile %q requires transport %q", endpoint.Profile, defaults.Transport)
		}
		return endpoint, nil
	}
	return Normalize(endpoint)
}

func parseTrojan(u *url.URL) (Link, error) {
	credential, host, port, err := parseAuthority(u)
	if err != nil {
		return Link{}, err
	}
	query := u.Query()
	endpoint, _ := DefaultProfile(ProfileTrojanTLS)
	endpoint.Host, endpoint.Port = host, port
	endpoint.Transport = first(query.Get("type"), endpoint.Transport)
	endpoint.Security = first(query.Get("security"), endpoint.Security)
	endpoint.ServerName = first(query.Get("sni"), host)
	endpoint.TLS = tlsFromQuery(query)
	endpoint, err = normalizeLinkEndpoint(endpoint)
	if err != nil {
		return Link{}, err
	}
	unknownParams := unknown(query, trojanKnown)
	if endpoint.CommunicationPort, endpoint.CommunicationPath, err = communicationFromQuery(unknownParams); err != nil {
		return Link{}, err
	}
	return Link{Endpoint: endpoint, User: User{UserLabel: labelFromURL(u), Credential: credential}, Unknown: unknownParams}, nil
}

func parseVLESS(u *url.URL) (Link, error) {
	credential, host, port, err := parseAuthority(u)
	if err != nil {
		return Link{}, err
	}
	if err := ValidateVLESSCredential(credential); err != nil {
		return Link{}, err
	}
	query := u.Query()
	endpoint, _ := DefaultProfile(ProfileVLESSTLSVision)
	if query.Get("type") == "xhttp" {
		maxConnections, err := maxConnectionsFromExtra(query)
		if err != nil {
			return Link{}, err
		}
		endpoint = Endpoint{Profile: ProfileVLESSXHTTPTLS, Protocol: "vless", Transport: "xhttp", Security: "tls",
			XHTTP: &XHTTPConfig{Host: query.Get("host"), Path: first(query.Get("path"), "/"), Mode: first(query.Get("mode"), "auto"), MaxConnections: maxConnections}, Metadata: map[string]string{}}
	}
	endpoint.Host, endpoint.Port = host, port
	endpoint.Transport = first(query.Get("type"), endpoint.Transport)
	endpoint.Security = first(query.Get("security"), endpoint.Security)
	endpoint.ServerName = first(query.Get("sni"), host)
	endpoint.TLS = tlsFromQuery(query)
	if flow := strings.TrimSpace(query.Get("flow")); flow != "" {
		endpoint.Metadata["flow"] = flow
	}
	endpoint, err = normalizeLinkEndpoint(endpoint)
	if err != nil {
		return Link{}, err
	}
	unknownParams := unknown(query, vlessKnown)
	if endpoint.CommunicationPort, endpoint.CommunicationPath, err = communicationFromQuery(unknownParams); err != nil {
		return Link{}, err
	}
	if endpoint.XHTTP != nil {
		delete(unknownParams, "host")
		delete(unknownParams, "path")
		delete(unknownParams, "mode")
		delete(unknownParams, "extra")
		delete(unknownParams, "extraData")
	}
	return Link{Endpoint: endpoint, User: User{UserLabel: labelFromURL(u), Credential: credential}, Unknown: unknownParams}, nil
}

func parseAuthority(u *url.URL) (string, string, int, error) {
	if u.User == nil || strings.TrimSpace(u.User.Username()) == "" {
		return "", "", 0, fmt.Errorf("connection credential is required")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return "", "", 0, fmt.Errorf("connection host is required")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return "", "", 0, fmt.Errorf("invalid connection port %q", u.Port())
	}
	return strings.TrimSpace(u.User.Username()), host, port, nil
}

func renderTrojan(endpoint Endpoint, user User, values url.Values) string {
	u := newURL("trojan", endpoint, user, values)
	return u.String()
}

func renderVLESS(endpoint Endpoint, user User, values url.Values) string {
	values = clone(values)
	if flow := strings.TrimSpace(endpoint.Metadata["flow"]); flow != "" {
		values.Set("flow", flow)
	}
	if endpoint.XHTTP != nil {
		if endpoint.XHTTP.Host != "" {
			values.Set("host", endpoint.XHTTP.Host)
		}
		values.Set("path", endpoint.XHTTP.Path)
		values.Set("mode", endpoint.XHTTP.Mode)
	}
	values.Set("encryption", "none")
	u := newURL("vless", endpoint, user, values)
	return u.String()
}

func newURL(scheme string, endpoint Endpoint, user User, values url.Values) *url.URL {
	values = clone(values)
	values.Set("security", endpoint.Security)
	values.Set("type", endpoint.Transport)
	if endpoint.ServerName != "" {
		values.Set("sni", endpoint.ServerName)
	}
	tls := endpoint.TLS
	if endpoint.XHTTP != nil {
		// Standard Xray share-link names, so that third-party clients honour the pin.
		if tls.PinnedPeerCertSHA256 != "" {
			values.Set("pcs", tls.PinnedPeerCertSHA256)
		}
		if tls.VerifyPeerCertByName != "" {
			values.Set("vcn", tls.VerifyPeerCertByName)
		}
		tls.PinnedPeerCertSHA256, tls.VerifyPeerCertByName = "", ""
	}
	writeTLS(values, tls)
	writeCommunication(values, endpoint)
	u := &url.URL{Scheme: scheme, Host: net.JoinHostPort(endpoint.Host, strconv.Itoa(endpoint.Port)), User: url.User(ActiveCredential(user)), RawQuery: values.Encode()}
	if strings.TrimSpace(user.UserLabel) != "" {
		u.Fragment = user.UserLabel
	}
	return u
}

func tlsFromQuery(values url.Values) TLSMetadata {
	pin := first(values.Get("xp2p_pin_sha256"), first(values.Get("pinnedPeerCertSha256"), values.Get("pcs")))
	verify := first(values.Get("xp2p_verify_name"), first(values.Get("verifyPeerCertByName"), values.Get("vcn")))
	return TLSMetadata{ALPN: splitALPN(values["alpn"]), AllowInsecure: boolValue(values.Get("allowInsecure")), PinnedPeerCertSHA256: strings.TrimSpace(pin), VerifyPeerCertByName: strings.TrimSpace(verify)}
}
func writeTLS(values url.Values, tls TLSMetadata) {
	if len(tls.ALPN) > 0 {
		values.Set("alpn", strings.Join(tls.ALPN, ","))
	}
	if tls.AllowInsecure {
		values.Set("allowInsecure", "1")
	}
	if tls.PinnedPeerCertSHA256 != "" {
		values.Set("xp2p_pin_sha256", tls.PinnedPeerCertSHA256)
	}
	if tls.VerifyPeerCertByName != "" {
		values.Set("xp2p_verify_name", tls.VerifyPeerCertByName)
	}
}
func labelFromURL(u *url.URL) string {
	label, err := url.PathUnescape(u.Fragment)
	if err == nil && strings.TrimSpace(label) != "" {
		return strings.TrimSpace(label)
	}
	if err != nil && strings.TrimSpace(u.Fragment) != "" {
		return strings.TrimSpace(u.Fragment)
	}
	for _, key := range linkLabelKeys {
		if label := strings.TrimSpace(u.Query().Get(key)); label != "" {
			return label
		}
	}
	return ""
}
func first(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}
func boolValue(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "1" || value == "true"
}
func splitALPN(values []string) []string {
	var out []string
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	}
	return out
}
func clone(values url.Values) url.Values {
	out := make(url.Values, len(values))
	for key, value := range values {
		out[key] = append([]string(nil), value...)
	}
	return out
}
func unknown(values url.Values, known map[string]struct{}) url.Values {
	out := url.Values{}
	for key, value := range values {
		if _, ok := known[key]; !ok {
			out[key] = append([]string(nil), value...)
		}
	}
	return out
}

var linkLabelKeys = []string{"email", "user", "username", "name", "remark", "remarks", "peer"}

var trojanKnown = known(append([]string{"security", "type", "sni", "alpn", "allowInsecure", "pinnedPeerCertSha256", "verifyPeerCertByName", "xp2p_pin_sha256", "xp2p_verify_name", "pcs", "vcn"}, linkLabelKeys...)...)
var vlessKnown = known(append([]string{"security", "type", "sni", "alpn", "allowInsecure", "pinnedPeerCertSha256", "verifyPeerCertByName", "xp2p_pin_sha256", "xp2p_verify_name", "pcs", "vcn", "flow", "encryption"}, linkLabelKeys...)...)

func known(keys ...string) map[string]struct{} {
	values := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		values[key] = struct{}{}
	}
	return values
}
