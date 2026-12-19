package subscription

import (
	"encoding/json"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func TestXP2PXHTTPSubscriptionCarriesTransportParameters(t *testing.T) {
	data, err := json.Marshal(controlplane.Subscription{Profile: "vless-xhttp-tls", Protocol: "vless", Transport: "xhttp", Security: "tls", Host: "hub.example", Port: 443, Parameters: map[string]string{"xhttp_path": "/custom", "xhttp_host": "front.example", "xhttp_mode": "stream-one"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := (XP2PControlDecoder{Credential: "550e8400-e29b-41d4-a716-446655440000", UserLabel: "alice"}).Decode(RawSnapshot{Data: data})
	if err != nil {
		t.Fatal(err)
	}
	ep := result.Offers[0].Endpoint
	if ep.Transport != "xhttp" || ep.XHTTP.Path != "/custom" || ep.XHTTP.Host != "front.example" || ep.XHTTP.Mode != "stream-one" || ep.XHTTP.MaxConnections != 1 || ep.Metadata["flow"] != "" {
		t.Fatalf("unexpected XHTTP subscription endpoint: %#v", ep)
	}
}
