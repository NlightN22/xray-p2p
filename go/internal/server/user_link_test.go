package server

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/tunnel"
)

// These strings are what third-party clients receive; change them deliberately.
func TestThirdPartyLinksPerProfile(t *testing.T) {
	const (
		pin    = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"
		uuid   = "550e8400-e29b-41d4-a716-446655440000"
		host   = "@edge.example:8443?"
		extra  = "extra=%7B%22xmux%22%3A%7B%22maxConnections%22%3A1%2C%22hMaxRequestTimes%22%3A900%2C%22hMaxReusableSecs%22%3A1800%7D%7D&"
		pins   = "pcs=" + pin + "&security=tls&sni=edge.example&"
		ours   = "&xp2p_pin_sha256=" + pin + "&xp2p_verify_name=edge.example#anna"
		trojan = "trojan://secret" + host
		vless  = "vless://" + uuid + host
	)
	cases := []struct {
		profile           tunnel.Profile
		credential        string
		plain, thirdParty string
	}{
		{
			tunnel.ProfileTrojanTLS, "secret",
			trojan + "security=tls&sni=edge.example&type=tcp" + ours,
			trojan + pins + "type=tcp&vcn=edge.example" + ours,
		},
		{
			tunnel.ProfileVLESSTLSVision, uuid,
			vless + "encryption=none&flow=xtls-rprx-vision&security=tls&sni=edge.example&type=tcp" + ours,
			vless + "encryption=none&flow=xtls-rprx-vision&" + pins + "type=tcp&vcn=edge.example" + ours,
		},
		{
			tunnel.ProfileVLESSXHTTPTLS, uuid,
			vless + "alpn=h2&encryption=none&mode=auto&path=%2Fp&" + pins + "type=xhttp&vcn=edge.example#anna",
			vless + "alpn=h2&encryption=none&" + extra + "mode=auto&path=%2Fp&" + pins + "type=xhttp&vcn=edge.example#anna",
		},
	}
	for _, item := range cases {
		params := trojanLinkParams{
			host: "edge.example", port: 8443, profile: item.profile, tlsEnabled: true,
			pinnedPeerSHA256: pin, verifyPeerCertName: "edge.example",
			xhttp: &tunnel.XHTTPConfig{Path: "/p", Mode: "auto", MaxConnections: 1},
		}
		plain, full, err := thirdPartyLinks(params, trojanClient{Email: "anna", Password: item.credential})
		if err != nil {
			t.Fatal(err)
		}
		if plain != item.plain || full != item.thirdParty {
			t.Errorf("%s:\nplain %s\nwant  %s\nfull  %s\nwant  %s", item.profile, plain, item.plain, full, item.thirdParty)
		}
		parsed, err := tunnel.ParseLink(full)
		if err != nil || parsed.Endpoint.TLS.PinnedPeerCertSHA256 != pin || parsed.Endpoint.TLS.VerifyPeerCertByName != "edge.example" || len(parsed.Unknown) != 0 {
			t.Errorf("%s: this release must accept the third-party link: %+v, %v", item.profile, parsed, err)
		}
	}
}
