package tunnel

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// DefaultCommunicationPort is the port of installations that never chose one.
const DefaultCommunicationPort = 62022

// Link parameters are x-optional-* so that earlier releases ignore them.
const (
	linkCommunicationPort = "x-optional-xp2p-port"
	linkCommunicationPath = "x-optional-xp2p-path"
)

// NormalizeCommunicationPath returns "" for no path or "/segment[/segment]".
func NormalizeCommunicationPath(raw string) (string, error) {
	value := strings.Trim(strings.TrimSpace(raw), "/")
	if value == "" {
		return "", nil
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("invalid communication path %q", raw)
		}
		for _, r := range segment {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("._~-", r) {
				return "", fmt.Errorf("invalid communication path %q", raw)
			}
		}
	}
	if value == "control" || strings.HasPrefix(value, "control/") {
		return "", fmt.Errorf("communication path %q is reserved", raw)
	}
	return "/" + value, nil
}

// NormalizeCommunication reduces the default port and path to the zero values.
func NormalizeCommunication(port int, path string) (int, string) {
	if port == DefaultCommunicationPort && path == "" {
		return 0, ""
	}
	return port, path
}

// CommunicationPortOrDefault resolves a stored port.
func CommunicationPortOrDefault(port int) int {
	if port <= 0 || port > 65535 {
		return DefaultCommunicationPort
	}
	return port
}

func communicationFromQuery(values url.Values) (int, string, error) {
	port := 0
	if raw := strings.TrimSpace(values.Get(linkCommunicationPort)); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 65535 {
			return 0, "", fmt.Errorf("invalid communication port %q", raw)
		}
		port = value
	}
	path, err := NormalizeCommunicationPath(values.Get(linkCommunicationPath))
	if err != nil {
		return 0, "", err
	}
	values.Del(linkCommunicationPort)
	values.Del(linkCommunicationPath)
	port, path = NormalizeCommunication(port, path)
	return port, path, nil
}

func writeCommunication(values url.Values, endpoint Endpoint) {
	port, path := NormalizeCommunication(endpoint.CommunicationPort, endpoint.CommunicationPath)
	if port == 0 && path == "" {
		return
	}
	values.Set(linkCommunicationPort, strconv.Itoa(CommunicationPortOrDefault(port)))
	if path != "" {
		values.Set(linkCommunicationPath, path)
	}
}
