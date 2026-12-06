package server

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
)

func TestHACandidateResolvesACLBeforePublishingIdentity(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", root)
	t.Setenv("XP2P_LOG_ROOT", filepath.Join(root, "logs"))
	previous := identitysync.State{Current: &identitysync.Generation{ID: "previous"}}
	store := identitysync.DefaultStore()
	if err := store.Save(previous); err != nil {
		t.Fatal(err)
	}
	previous, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	generation := identitysync.Generation{ID: "replicated", ProviderInstanceID: "provider",
		Subjects: map[string]identitysync.Subject{"alice": {ExternalSubject: "alice", UserLabel: "idp-alice@xp2p.local", Active: true}},
		Groups:   map[string]identitysync.Group{"engineering": {ID: "engineering", DirectMembers: []string{"alice"}}}}
	payload, err := json.Marshal(generation)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := haIdentityCandidate(previous, payload, []byte(`["idp-alice@xp2p.local"]`))
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		serverReverseStateKey:  map[string]serverReverseChannel{"portal": {Tag: "portal", Domain: "portal"}},
		serverRedirectRulesKey: []map[string]any{{"domain": "engineering.internal", "outbound_tag": "portal", "access": "restricted", "groups": []string{"engineering"}}},
	}
	artifacts, err := compileServerRuntimeCandidateWithIdentity(doc, candidate)
	if err != nil {
		t.Fatal(err)
	}
	var compiled map[string]any
	if err := json.Unmarshal(artifacts.XrayJSON, &compiled); err != nil {
		t.Fatal(err)
	}
	rule := findRedirectRule(extractRoutingRules(t, compiled), "portal", "engineering.internal", "")
	if rule == nil || len(extractStringSlice(rule["user"])) != 1 || extractStringSlice(rule["user"])[0] != "idp-alice@xp2p.local" {
		t.Fatalf("candidate ACL was compiled against stale identity: %v", rule)
	}
	saved, err := store.Load()
	if err != nil || !reflect.DeepEqual(saved, previous) {
		t.Fatal("compiling an uncommitted HA candidate published identity state")
	}
	failed := errors.New("desired persistence failed")
	if err := persistHAIdentityDesired(store, previous, candidate, func() error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("persistence failure was hidden: %v", err)
	}
	saved, err = store.Load()
	if err != nil || !reflect.DeepEqual(saved, previous) {
		t.Fatal("failed Desired commit did not restore the prior identity generation")
	}
	if err := persistHAIdentityDesired(store, previous, candidate, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	saved, err = store.Load()
	if err != nil || saved.Current.ID != "replicated" {
		t.Fatal("successful Desired commit did not persist the matching identity generation")
	}
}
