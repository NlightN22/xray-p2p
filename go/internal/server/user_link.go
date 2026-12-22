package server

import "github.com/NlightN22/xray-p2p/go/internal/tunnel"

// thirdPartyLinks returns the link xp2p prints and its form for other clients.
func thirdPartyLinks(params trojanLinkParams, client trojanClient) (string, string, error) {
	plain, err := userConnectionLink(params, client)
	if err != nil {
		return "", "", err
	}
	full, err := tunnel.WithStandardPins(plain)
	if err != nil {
		return "", "", err
	}
	if params.profile == tunnel.ProfileVLESSXHTTPTLS {
		if full, err = tunnel.WithXMUXExtra(full, params.xhttp); err != nil {
			return "", "", err
		}
	}
	return plain, full, nil
}

// userConnectionLink renders the link of a user for the current server profile.
func userConnectionLink(params trojanLinkParams, client trojanClient) (string, error) {
	var link string
	var err error
	switch params.profile {
	case tunnel.ProfileVLESSXHTTPTLS:
		link, err = buildXHTTPLink(params, client.Password, client.Email)
	case tunnel.ProfileVLESSTLSVision:
		link, err = buildVLESSLink(params.host, params.port, client.Password, client.Email, tunnel.TLSMetadata{
			PinnedPeerCertSHA256: params.pinnedPeerSHA256,
			VerifyPeerCertByName: params.verifyPeerCertName,
		})
	default:
		link, err = buildTrojanLink(params.host, params.port, client.Password, client.Email, params.tlsEnabled, params.pinnedPeerSHA256, params.verifyPeerCertName)
	}
	if err != nil {
		return "", err
	}
	return linkWithCommunication(link, params.communication)
}
