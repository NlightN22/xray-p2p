package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func TestCachedRuntimeReloadsOnlyChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.json")
	loads := 0
	load := cachedRuntime(path, func() (controlplane.Runtime, error) {
		loads++
		return controlplane.Runtime{}, nil
	})
	read := func(want int) {
		t.Helper()
		if _, err := load(); err != nil {
			t.Fatal(err)
		}
		if loads != want {
			t.Fatalf("loads = %d, want %d", loads, want)
		}
	}
	if _, err := load(); err == nil {
		t.Fatal("missing file must fail")
	}
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	read(1)
	read(1)
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	read(2)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := load(); err == nil {
		t.Fatal("removed file must not serve the cache")
	}
}
