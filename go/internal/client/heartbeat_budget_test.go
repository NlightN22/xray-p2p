package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/heartbeat"
)

type stalledReadyClient struct{}

func (stalledReadyClient) Do(req *http.Request) (*http.Response, error) {
	body := "{}"
	switch req.URL.Path {
	case controlplane.PathReady:
		<-req.Context().Done()
		return nil, req.Context().Err()
	case controlplane.PathPing:
		var ping controlplane.PingRequest
		if err := json.NewDecoder(req.Body).Decode(&ping); err != nil {
			return nil, err
		}
		data, err := json.Marshal(controlplane.PingResponse{Nonce: ping.Nonce})
		if err != nil {
			return nil, err
		}
		body = string(data)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (stalledReadyClient) Shutdown(context.Context) error { return nil }

func TestHeartbeatStalledDiscoveryDoesNotStarveProbe(t *testing.T) {
	store, err := heartbeat.NewStore(filepath.Join(t.TempDir(), "heartbeat.json"))
	if err != nil {
		t.Fatal(err)
	}
	endpoint := clientEndpointRecord{Hostname: "edge.example", Tag: "proxy-edge", User: "alice", Password: "secret"}
	runner := &heartbeatRunner{store: store, interval: time.Second, timeout: 100 * time.Millisecond, socks: "127.0.0.1:1"}
	runner.clients = newControlHTTPPool(runner.timeout, runner.socks)
	runner.clients.clients[controlHTTPClientKey(endpoint, runner.socks, runner.timeout)] = stalledReadyClient{}

	runner.pingEndpoint(context.Background(), endpoint, 0)

	entries := store.Snapshot(time.Now(), time.Minute)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entry := entries[0].Entry; entry.Status != heartbeat.StatusHealthy || entry.Capability != heartbeat.CapabilityXP2PHeartbeat {
		t.Fatalf("status = %q, capability = %q, entry = %+v", entry.Status, entry.Capability, entry)
	}
}
