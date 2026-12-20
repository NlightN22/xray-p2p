package output

import (
	"os"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func TestDesiredSnapshotDetectsChanges(t *testing.T) {
	t.Setenv("XP2P_CONFIG_ROOT", t.TempDir())
	before, ok := desiredSnapshot("server user disable")
	if !ok {
		t.Fatal("missing Desired must be readable as empty")
	}
	path, err := config.DesiredConfigPathForRole("server")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[server]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, ok := desiredSnapshot("server user disable")
	if !ok || string(before) == string(after) {
		t.Fatalf("change not detected: %q %q", before, after)
	}
}
