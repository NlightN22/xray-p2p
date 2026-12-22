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
