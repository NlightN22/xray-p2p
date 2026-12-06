package client

import (
	"strings"
	"time"
)

func selectedClientReverse(desired clientInstallState, selector endpointSelectorState) map[string]clientReverseChannel {
	resolved := make(map[string]clientReverseChannel, len(desired.Reverse))
	for key, channel := range desired.Reverse {
		if channel.GroupTag != "" {
			channel.EndpointTag = ""
			for _, raw := range desired.EndpointGroups {
				if !strings.EqualFold(raw.Tag, channel.GroupTag) {
					continue
				}
				group, err := raw.normalized()
				if err != nil {
					break
				}
				if selected, ok := selectEndpointGroup(group, desired.Endpoints, selector.Groups[strings.ToLower(group.GroupID)], time.Now().UTC()); ok {
					channel.EndpointTag = selected
				}
			}
		}
		resolved[key] = channel
	}
	return activeClientReverseForRules(resolved, desired.Endpoints)
}
