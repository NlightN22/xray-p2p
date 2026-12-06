package xraylive

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"google.golang.org/grpc"
)

func TestRuntimeAPIWaitsForStartingCore(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(3200 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_ = server.Serve(listener)
		}
	}()
	t.Cleanup(func() {
		cancel()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	dir := t.TempDir()
	requestPath := filepath.Join(dir, "apply.request")
	req, err := apply.NewRequest("client")
	if err != nil {
		t.Fatal(err)
	}
	if err := apply.WriteRequest(requestPath, req, ""); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"api":{"listen":%q}}`, listener.Addr().String())
	if err := os.WriteFile(filepath.Join(dir, "xray.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WaitForPendingAPI(ctx, requestPath, filepath.Join(dir, "apply.error"), "client", dir); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeAPIWaitIgnoresCompletedRequest(t *testing.T) {
	dir := t.TempDir()
	if err := WaitForPendingAPI(t.Context(), filepath.Join(dir, "apply.request"), "", "client", dir); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeAPIWaitHonorsCallerDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = dialRuntimeAPI(ctx, listener.Addr().String())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected caller deadline, got %v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("API readiness wait ignored caller deadline")
	}
}
