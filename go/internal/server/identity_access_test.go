//go:build windows || linux

package server

import (
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
)

func TestReconcileIdentityAccessKeepsOperatorChoice(t *testing.T) {
	const synced, manual = "idp-synced@xp2p.local", "idp-manual@xp2p.local"
	doc := map[string]any{}
	setServerUsers(doc, []trojanClient{
		{Email: synced, Password: "a", ManagedByIdentity: true},
		{Email: manual, Password: "b", ManagedByIdentity: true, Disabled: true},
	})
	apply := func(active bool) map[string]trojanClient {
		t.Helper()
		state := identitysync.State{
			Transaction: &identitysync.Transaction{CandidateGenerationID: "g"},
			Pending: &identitysync.Generation{ID: "g", ProviderInstanceID: "p", Subjects: map[string]identitysync.Subject{
				"1": {UserLabel: synced, Active: active},
				"2": {UserLabel: manual, Active: active},
			}},
		}
		if _, err := reconcileIdentityAccess(doc, state); err != nil {
			t.Fatal(err)
		}
		users, err := decodeServerTrojanUsers(doc)
		if err != nil {
			t.Fatal(err)
		}
		byLabel := map[string]trojanClient{}
		for _, user := range users {
			byLabel[user.Email] = user
		}
		return byLabel
	}
	off := apply(false)
	if !off[synced].Disabled || !off[synced].DisabledByIdentity || off[manual].DisabledByIdentity {
		t.Fatalf("lost access: %+v", off)
	}
	on := apply(true)
	if on[synced].Disabled || on[synced].Password != "a" {
		t.Fatalf("restored access: %+v", on[synced])
	}
	if !on[manual].Disabled {
		t.Fatal("sync enabled a user disabled by the operator")
	}
}

func TestIdentityReconcileCoversUsersTheCacheForgot(t *testing.T) {
	label := func(instance, id string) string {
		value, err := identity.ManagedUserLabel(instance, id)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	outside, gone, foreign := label("p", "outside"), label("p", "gone"), label("old", "someone")
	doc := map[string]any{}
	setServerUsers(doc, []trojanClient{
		{Email: outside, Password: "a", ManagedByIdentity: true},
		{Email: gone, Password: "b", ManagedByIdentity: true, IdentityProvider: "p"},
		{Email: foreign, Password: "c", ManagedByIdentity: true, IdentityProvider: "old"},
	})
	state := identitysync.State{
		Current:     &identitysync.Generation{ProviderInstanceID: "old", Subjects: map[string]identitysync.Subject{"someone": {UserLabel: foreign}}},
		Transaction: &identitysync.Transaction{CandidateGenerationID: "g"},
		Pending:     &identitysync.Generation{ID: "g", ProviderInstanceID: "p", ProviderSubjects: []string{"outside"}},
	}
	if _, err := reconcileAuthoritativeIdentityRemovals(doc, state); err != nil {
		t.Fatal(err)
	}
	if _, err := reconcileIdentityAccess(doc, state); err != nil {
		t.Fatal(err)
	}
	users, err := decodeServerTrojanUsers(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].Email != outside || !users[0].DisabledByIdentity || users[1].Email != foreign || users[1].Disabled {
		t.Fatalf("unexpected users: %+v", users)
	}
}

func TestSetUserEnabledReplacesIdentityChoice(t *testing.T) {
	users := []trojanClient{{Email: "idp-one@xp2p.local", Disabled: true, DisabledByIdentity: true}}
	changed, err := setTrojanUsersEnabled(users, users[0].Email, false, false)
	if err != nil || !changed || users[0].DisabledByIdentity {
		t.Fatalf("changed=%v err=%v user=%+v", changed, err, users[0])
	}
}

func TestFindIdentitySubjectByEmail(t *testing.T) {
	generation := &identitysync.Generation{Subjects: map[string]identitysync.Subject{
		"1": {UserLabel: "idp-one@xp2p.local", Email: "a@example.test"},
		"2": {UserLabel: "idp-two@xp2p.local", Email: "b@example.test"},
		"3": {UserLabel: "idp-three@xp2p.local", Email: "b@example.test"},
	}}
	subject, err := findIdentitySubject(generation, "A@example.test")
	if err != nil || subject.UserLabel != "idp-one@xp2p.local" {
		t.Fatalf("subject=%+v err=%v", subject, err)
	}
	for _, requested := range []string{"b@example.test", "c@example.test"} {
		if _, err := findIdentitySubject(generation, requested); err == nil {
			t.Fatalf("%s must be rejected", requested)
		}
	}
}
