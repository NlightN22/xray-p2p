package controlplane

import (
	"maps"
	"net/http"
	"strings"
	"time"
)

const (
	HeaderCapabilities      = "X-XP2P-Capabilities"
	CapabilityCommunication = "communication"

	ParameterCommunicationPort = "communication_port"
	ParameterCommunicationPath = "communication_path"
)

// subscriptionFor hides the communication settings from clients that cannot
// store them: their generation would otherwise never converge.
func subscriptionFor(r *http.Request, sub Subscription, now time.Time) (Subscription, error) {
	if sub.Parameters[ParameterCommunicationPort] == "" || strings.Contains(r.Header.Get(HeaderCapabilities), CapabilityCommunication) {
		return sub, nil
	}
	sub.Parameters = maps.Clone(sub.Parameters)
	delete(sub.Parameters, ParameterCommunicationPort)
	delete(sub.Parameters, ParameterCommunicationPath)
	sub.Generation = ""
	return BuildSubscription(sub, now, time.Hour)
}
