package server

// SubscriptionURL is the address issued to one user.
type SubscriptionURL struct {
	User string `json:"user"`
	URL  string `json:"url"`
	// SelfSigned warns that client applications will not trust the address.
	SelfSigned bool `json:"self_signed"`
}
