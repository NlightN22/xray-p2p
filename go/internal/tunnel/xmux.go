package tunnel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// The XMUX limits xp2p applies next to maxConnections.
const (
	xmuxRequestTimes = 900
	xmuxReusableSecs = 1800
)

type linkExtra struct {
	XMUX *linkXMUX `json:"xmux"`
}

type linkXMUX struct {
	MaxConnections int32 `json:"maxConnections"`
	RequestTimes   int   `json:"hMaxRequestTimes"`
	ReusableSecs   int   `json:"hMaxReusableSecs"`
}

var errLinkExtra = fmt.Errorf("XHTTP link extra settings are unsupported")

// WithStandardPins repeats the xp2p certificate pin under the Xray share-link
// names that third-party clients read. xp2p 0.3.2 and earlier reject these
// names, so it is only meant for third-party output.
func WithStandardPins(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse connection link: %w", err)
	}
	query := u.Query()
	changed := false
	for ours, standard := range map[string]string{"xp2p_pin_sha256": "pcs", "xp2p_verify_name": "vcn"} {
		if value := query.Get(ours); value != "" && query.Get(standard) == "" {
			query.Set(standard, value)
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// WithXMUXExtra adds the XMUX settings to an XHTTP link in the form Xray-based
// clients read. Other links are returned unchanged. Releases before this one
// reject the parameter, so it is only meant for third-party clients.
func WithXMUXExtra(raw string, settings *XHTTPConfig) (string, error) {
	if settings == nil || settings.MaxConnections <= 0 {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse connection link: %w", err)
	}
	query := u.Query()
	if query.Get("type") != "xhttp" {
		return raw, nil
	}
	data, err := json.Marshal(linkExtra{XMUX: &linkXMUX{
		MaxConnections: settings.MaxConnections, RequestTimes: xmuxRequestTimes, ReusableSecs: xmuxReusableSecs,
	}})
	if err != nil {
		return "", fmt.Errorf("encode XHTTP link extra: %w", err)
	}
	query.Set("extra", string(data))
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// maxConnectionsFromExtra accepts only what WithXMUXExtra writes.
func maxConnectionsFromExtra(query url.Values) (int32, error) {
	if query.Get("extraData") != "" {
		return 0, errLinkExtra
	}
	raw := strings.TrimSpace(query.Get("extra"))
	if raw == "" {
		return 0, nil
	}
	var extra linkExtra
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&extra); err != nil || decoder.More() || extra.XMUX == nil {
		return 0, errLinkExtra
	}
	x := extra.XMUX
	if x.MaxConnections <= 0 || x.RequestTimes != xmuxRequestTimes || x.ReusableSecs != xmuxReusableSecs {
		return 0, errLinkExtra
	}
	return x.MaxConnections, nil
}
