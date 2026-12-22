package clientcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

type installLink struct {
	ServerAddress    string
	ServerPort       string
	User             string
	Password         string
	ServerName       string
	ServerNameSet    bool
	ALPN             []string
	AllowInsecure    bool
	AllowInsecureSet bool
	PinnedPeerSHA256 string
	VerifyPeerName   string
	Profile          string
	Protocol         string
	Transport        string
	Security         string
	Flow             string
	XHTTP            *tunnel.XHTTPConfig

	CommunicationPort int
	CommunicationPath string
}

func parseInstallLink(raw string) (installLink, error) {
	parsed, err := tunnel.ParseLink(raw)
	if err != nil {
		return installLink{}, err
	}
	for key := range parsed.Unknown {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(key)), "x-optional-") {
			return installLink{}, fmt.Errorf("unsupported connection link parameter %q", key)
		}
	}
	endpoint := parsed.Endpoint
	return installLink{
		ServerAddress:    endpoint.Host,
		ServerPort:       strconv.Itoa(endpoint.Port),
		User:             parsed.User.UserLabel,
		Password:         tunnel.ActiveCredential(parsed.User),
		ServerName:       endpoint.ServerName,
		ServerNameSet:    endpoint.ServerName != "",
		ALPN:             endpoint.TLS.ALPN,
		AllowInsecure:    endpoint.TLS.AllowInsecure,
		AllowInsecureSet: endpoint.TLS.AllowInsecure,
		PinnedPeerSHA256: endpoint.TLS.PinnedPeerCertSHA256,
		VerifyPeerName:   endpoint.TLS.VerifyPeerCertByName,
		Profile:          string(endpoint.Profile),
		Protocol:         endpoint.Protocol,
		Transport:        endpoint.Transport,
		Security:         endpoint.Security,
		Flow:             endpoint.Metadata["flow"],
		XHTTP:            endpoint.XHTTP,

		CommunicationPort: endpoint.CommunicationPort,
		CommunicationPath: endpoint.CommunicationPath,
	}, nil
}

// installCommunication applies explicit values over the ones of the link.
func installCommunication(link installLink, port, path string) (int, string, error) {
	resultPort, resultPath := link.CommunicationPort, link.CommunicationPath
	if raw := strings.TrimSpace(port); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 65535 {
			return 0, "", fmt.Errorf("invalid communication port %q", raw)
		}
		resultPort = value
	}
	if strings.TrimSpace(path) != "" {
		value, err := tunnel.NormalizeCommunicationPath(path)
		if err != nil {
			return 0, "", err
		}
		resultPath = value
	}
	resultPort, resultPath = tunnel.NormalizeCommunication(resultPort, resultPath)
	return resultPort, resultPath, nil
}
