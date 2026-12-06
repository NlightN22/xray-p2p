package ha

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCoordinatorRequiresCommittedQuorum(t *testing.T) {
	receiver, err := NewStoreWithLocalID("backup", []Peer{{ID: "primary", Secret: "shared"}}, testGeneration(1))
	if err != nil {
		t.Fatal(err)
	}
	receiver.SetCommitter(func(Generation) error { return errors.New("runtime API not ready") })
	server := httptest.NewTLSServer(NewHTTPHandler(receiver))
	defer server.Close()
	coordinator, err := NewStoreWithLocalID("primary", []Peer{{ID: "backup", Endpoint: server.URL, Secret: "shared"}}, testGeneration(1))
	if err != nil {
		t.Fatal(err)
	}
	syncer := Coordinator{Client: SyncClient{HTTPClient: server.Client()}}
	err = syncer.Sync(t.Context(), coordinator, testGeneration(2))
	if !errors.Is(err, ErrQuorumUnavailable) || !strings.Contains(err.Error(), "runtime API not ready") {
		t.Fatalf("commit error = %v", err)
	}
	if coordinator.Committed().Number != 1 || receiver.Committed().Number != 1 {
		t.Fatal("failed remote commit advanced the committed generation")
	}
	_, pending, _ := coordinator.Status()
	if pending != nil {
		t.Fatal("failed synchronization retained its local candidate")
	}
	receiver.SetCommitter(nil)
	if err := syncer.Sync(t.Context(), coordinator, testGeneration(2)); err != nil {
		t.Fatal(err)
	}
	if coordinator.Committed().Number != 2 || receiver.Committed().Number != 2 {
		t.Fatal("recovered synchronization did not commit both peers")
	}
}
