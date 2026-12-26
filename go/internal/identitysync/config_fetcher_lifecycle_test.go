//go:build windows || linux

package identitysync

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

type fakeKeycloak struct {
	users    []keycloakUser
	issued   atomic.Int32
	expireAt int32
	requests atomic.Int32
}

func (k *fakeKeycloak) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/realms/corp/protocol/openid-connect/token" {
		if r.PostFormValue("grant_type") != "client_credentials" || r.PostFormValue("client_id") != "xp2p" || r.PostFormValue("client_secret") != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprintf(w, `{"access_token":"token-%d"}`, k.issued.Add(1))
		return
	}
	// The first token stops working after expireAt API requests.
	expired := k.expireAt > 0 && k.requests.Add(1) > k.expireAt && r.Header.Get("Authorization") == "Bearer token-1"
	if expired || r.Header.Get("Authorization") == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/admin/realms/corp/users":
		writePage(w, r, k.users)
	case "/admin/realms/corp/groups":
		writePage(w, r, []keycloakGroup{{ID: "g1", Name: "staff", SubGroupCount: 1}})
	case "/admin/realms/corp/groups/g1/children":
		writePage(w, r, []keycloakGroup{{ID: "g2", Name: "admins"}})
	case "/admin/realms/corp/groups/g1/members":
		writePage(w, r, k.users[:1])
	case "/admin/realms/corp/groups/g2/members":
		writePage(w, r, k.users[1:2])
	default:
		http.NotFound(w, r)
	}
}

func writePage[T any](w http.ResponseWriter, r *http.Request, all []T) {
	first, _ := strconv.Atoi(r.URL.Query().Get("first"))
	size, _ := strconv.Atoi(r.URL.Query().Get("max"))
	first = min(first, len(all))
	_ = json.NewEncoder(w).Encode(all[first:min(first+size, len(all))])
}

func keycloakFetcher(url, secret string) ConfigFetcher {
	return ConfigFetcher{Config: config.IdentityProviderConfig{
		Secret: secret,
		SCIM:   config.SCIMProviderConfig{Endpoint: url + "/admin/realms/corp", ClientID: "xp2p", PageSize: 20},
	}}
}

func TestKeycloakSnapshotReadsAllPagesAndRenewsToken(t *testing.T) {
	fake := &fakeKeycloak{expireAt: 3}
	for i := range 250 {
		fake.users = append(fake.users, keycloakUser{ID: fmt.Sprintf("u%03d", i), Email: fmt.Sprintf("u%03d@example.test", i), EmailVerified: true, Enabled: true})
	}
	fake.users[1].Enabled = false
	fake.users[2].EmailVerified = false
	var connections atomic.Int32
	server := httptest.NewUnstartedServer(fake)
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.Start()
	defer server.Close()

	ref := ProviderRef{InstanceID: "corp", Kind: ProviderSCIM}
	snapshot, err := keycloakFetcher(server.URL, "s3cret").FetchSnapshot(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Complete || len(snapshot.Subjects) != 250 {
		t.Fatalf("subjects = %d, complete = %v", len(snapshot.Subjects), snapshot.Complete)
	}
	if got := snapshot.Subjects[1].InactiveReason; got != InactiveDisabled {
		t.Fatalf("disabled user reason = %q", got)
	}
	if got := snapshot.Subjects[2].InactiveReason; got != InactiveEmailUnverified {
		t.Fatalf("unverified user reason = %q", got)
	}
	if len(snapshot.Groups) != 2 || snapshot.Groups[1].ID != "staff/admins" || snapshot.Groups[0].MemberGroups[0] != "staff/admins" {
		t.Fatalf("unexpected groups: %+v", snapshot.Groups)
	}
	if fake.issued.Load() != 2 {
		t.Fatalf("tokens issued = %d, want 2", fake.issued.Load())
	}
	if got := connections.Load(); got != 1 {
		t.Fatalf("snapshot opened %d connections, want 1", got)
	}
}

// Repeated scheduled synchronizations must not accumulate connections.
func TestKeycloakRepeatedSnapshotsReleaseConnections(t *testing.T) {
	var open atomic.Int32
	server := httptest.NewUnstartedServer(&fakeKeycloak{users: []keycloakUser{{ID: "u1"}, {ID: "u2"}}})
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			open.Add(1)
		case http.StateClosed, http.StateHijacked:
			open.Add(-1)
		}
	}
	server.Start()
	defer server.Close()

	for range 50 {
		if _, err := keycloakFetcher(server.URL, "s3cret").FetchSnapshot(t.Context(), ProviderRef{InstanceID: "corp", Kind: ProviderSCIM}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for open.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := open.Load(); got != 0 {
		t.Fatalf("connections left open after 50 snapshots: %d", got)
	}
}

func TestKeycloakSnapshotRejectsWrongSecret(t *testing.T) {
	server := httptest.NewServer(&fakeKeycloak{})
	defer server.Close()
	_, err := keycloakFetcher(server.URL, "wrong").FetchSnapshot(t.Context(), ProviderRef{InstanceID: "corp", Kind: ProviderSCIM})
	if err == nil {
		t.Fatal("wrong client secret was accepted")
	}
}
