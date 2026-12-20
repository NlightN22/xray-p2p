// Package pingwire defines the UDP diagnostic datagrams.
package pingwire

import "bytes"

// Replies use a different prefix, so two responders can never bounce a packet.
const (
	RequestPrefix = "XP2PING1"
	ReplyPrefix   = "XP2PONG1"
	NonceSize     = 20
)

// Reply returns the response for a diagnostic datagram. The reply is never
// larger than the request, so a responder cannot amplify traffic.
func Reply(packet []byte) ([]byte, bool) {
	if len(packet) != len(RequestPrefix)+NonceSize || !bytes.HasPrefix(packet, []byte(RequestPrefix)) {
		return nil, false
	}
	return append([]byte(ReplyPrefix), packet[len(RequestPrefix):]...), true
}
