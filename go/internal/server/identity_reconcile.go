//go:build windows || linux

package server

import (
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
)

func reconcileAuthoritativeIdentityRemovals(doc map[string]any, state identitysync.State) (bool, error) {
	desiredUsers, err := decodeServerTrojanUsers(doc)
	if err != nil {
		return false, err
	}
	labels := removedAuthoritativeIdentityLabels(state)
	deleted, err := deletedManagedLabels(desiredUsers, state)
	if err != nil {
		return false, err
	}
	labels = append(labels, deleted...)
	changed := false
	for _, label := range labels {
		filtered := make([]trojanClient, 0, len(desiredUsers))
		removedUser := false
		for _, user := range desiredUsers {
			if strings.EqualFold(strings.TrimSpace(user.Email), label) && user.ManagedByIdentity {
				removedUser = true
				continue
			}
			filtered = append(filtered, user)
		}
		if removedUser {
			desiredUsers = filtered
			setServerUsers(doc, desiredUsers)
			if err := moveSubscriptionToken(doc, label, ""); err != nil {
				return false, err
			}
			changed = true
		}
		purged, err := purgeUserReverseAndRedirectsDoc(doc, RemoveUserOptions{}, label)
		if err != nil {
			return false, err
		}
		changed = changed || purged
	}
	return changed, nil
}

func removedAuthoritativeIdentityLabels(state identitysync.State) []string {
	if state.Current == nil || state.Pending == nil || state.Transaction == nil || state.Transaction.CandidateGenerationID != state.Pending.ID {
		return nil
	}
	// Replacing the provider detaches its accounts; it never removes them.
	if state.Current.ProviderInstanceID != state.Pending.ProviderInstanceID {
		return nil
	}
	providerSubjects := map[string]struct{}{}
	for _, id := range state.Pending.ProviderSubjects {
		providerSubjects[strings.TrimSpace(id)] = struct{}{}
	}
	hasProviderSnapshotSubjects := len(providerSubjects) > 0
	var labels []string
	for id, subject := range state.Current.Subjects {
		if _, ok := state.Pending.Subjects[id]; ok {
			continue
		}
		if hasProviderSnapshotSubjects {
			if _, ok := providerSubjects[id]; ok {
				continue
			}
		}
		label := strings.TrimSpace(subject.UserLabel)
		if identity.IsManagedUserLabel(label) {
			labels = append(labels, label)
		}
	}
	return labels
}

func pendingIdentity(state identitysync.State) bool {
	return state.Pending != nil && state.Transaction != nil && state.Transaction.CandidateGenerationID == state.Pending.ID
}

// providerLabels returns the labels of every account the provider still has,
// including those outside the scope.
func providerLabels(state identitysync.State) (map[string]bool, error) {
	labels := map[string]bool{}
	for _, id := range state.Pending.ProviderSubjects {
		label, err := identity.ManagedUserLabel(state.Pending.ProviderInstanceID, id)
		if err != nil {
			return nil, err
		}
		if state.Current != nil && state.Current.ProviderInstanceID == state.Pending.ProviderInstanceID {
			if known, ok := state.Current.Subjects[id]; ok {
				label = known.UserLabel
			}
		}
		labels[strings.ToLower(label)] = true
	}
	for _, subject := range state.Pending.Subjects {
		labels[strings.ToLower(subject.UserLabel)] = true
	}
	return labels, nil
}

// deletedManagedLabels finds users of this provider whose account is gone,
// even when the cache no longer remembers them.
func deletedManagedLabels(users []trojanClient, state identitysync.State) ([]string, error) {
	if !pendingIdentity(state) || state.Pending.ProviderInstanceID == "" {
		return nil, nil
	}
	present, err := providerLabels(state)
	if err != nil {
		return nil, err
	}
	var labels []string
	for _, user := range users {
		if user.ManagedByIdentity && user.IdentityProvider == state.Pending.ProviderInstanceID && !present[strings.ToLower(user.Email)] {
			labels = append(labels, user.Email)
		}
	}
	return labels, nil
}

// reconcileIdentityAccess disables managed users whose account lost access and
// restores those that sync disabled before. Operator choices are kept.
func reconcileIdentityAccess(doc map[string]any, state identitysync.State) (bool, error) {
	if !pendingIdentity(state) {
		return false, nil
	}
	active := map[string]bool{}
	for _, subject := range state.Pending.Subjects {
		active[strings.ToLower(subject.UserLabel)] = subject.Active
	}
	present, err := providerLabels(state)
	if err != nil {
		return false, err
	}
	users, err := decodeServerTrojanUsers(doc)
	if err != nil {
		return false, err
	}
	instance := state.Pending.ProviderInstanceID
	changed := false
	for i := range users {
		label := strings.ToLower(users[i].Email)
		// A user of this provider that is not in Pending is outside the scope.
		if !users[i].ManagedByIdentity || !present[label] {
			continue
		}
		if users[i].IdentityProvider != instance {
			users[i].IdentityProvider = instance
			changed = true
		}
		allowed := active[label]
		switch {
		case !allowed && !users[i].Disabled:
			users[i].Disabled, users[i].DisabledByIdentity = true, true
			changed = true
		case allowed && users[i].DisabledByIdentity:
			users[i].Disabled, users[i].DisabledByIdentity = false, false
			changed = true
		}
	}
	if changed {
		setServerUsers(doc, users)
	}
	return changed, nil
}
