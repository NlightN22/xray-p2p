package identity

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"slices"
)

const (
	communicationPortMin = 20000
	communicationPortMax = 49999
)

// NewCommunicationPort picks a random port in 20000-49999 outside the excluded ones.
func NewCommunicationPort(excluded ...int) (int, error) {
	for range 100 {
		offset, err := rand.Int(rand.Reader, big.NewInt(communicationPortMax-communicationPortMin+1))
		if err != nil {
			return 0, fmt.Errorf("generate communication port: %w", err)
		}
		if port := communicationPortMin + int(offset.Int64()); !slices.Contains(excluded, port) {
			return port, nil
		}
	}
	return 0, fmt.Errorf("generate communication port: no free value")
}

// NewCommunicationPath returns a random URL path prefix.
func NewCommunicationPath() (string, error) {
	token, err := newBase32Token(10)
	if err != nil {
		return "", fmt.Errorf("generate communication path: %w", err)
	}
	return "/" + token, nil
}
