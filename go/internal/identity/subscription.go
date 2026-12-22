package identity

import "fmt"

// NewSubscriptionToken returns the secret part of a user's subscription URL.
func NewSubscriptionToken() (string, error) {
	token, err := NewSecret(24)
	if err != nil {
		return "", fmt.Errorf("generate subscription token: %w", err)
	}
	return token, nil
}
