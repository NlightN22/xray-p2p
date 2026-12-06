package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"strings"
)

// ReverseCredential derives a channel-specific account without rotating the
// existing tunnel credential or persisting additional secrets in Desired.
func ReverseCredential(credential, channel string) (string, error) {
	credential = strings.TrimSpace(credential)
	channel = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(channel), "."))
	if credential == "" || channel == "" {
		return "", fmt.Errorf("reverse credential requires a tunnel credential and channel")
	}
	mac := hmac.New(sha256.New, []byte(credential))
	mac.Write([]byte("xp2p:reverse:v1\x00" + channel))
	id := mac.Sum(nil)[:16]
	id[6] = id[6]&0x0f | 0x50
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}
