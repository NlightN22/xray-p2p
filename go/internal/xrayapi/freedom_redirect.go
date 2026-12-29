package xrayapi

import (
	"errors"
	"fmt"
	"net"
	"strconv"

	commonprotocol "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonprotocol"
	freedomconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/freedomconfig"
)

// freedomRedirect converts the "host:port" override; port 0 keeps the requested port.
func freedomRedirect(raw any) (*freedomconfig.DestinationOverride, error) {
	if raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok {
		return nil, errors.New("freedom redirect must be a string")
	}
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		return nil, fmt.Errorf("freedom redirect %q: %w", value, err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("freedom redirect port %q: %w", portText, err)
	}
	address, err := ipOrDomain(host)
	if err != nil {
		return nil, err
	}
	return &freedomconfig.DestinationOverride{Server: &commonprotocol.ServerEndpoint{Address: address, Port: uint32(port)}}, nil
}
