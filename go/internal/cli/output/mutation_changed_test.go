package output

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func TestConfigStateIgnoresFormattingButNotContent(t *testing.T) {
	t.Setenv("XP2P_CONFIG_ROOT", t.TempDir())
	path, err := config.DesiredConfigPathForRole("server")
	if err != nil {
		t.Fatal(err)
	}
	read := func(content string) map[string]any {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		state, err := configState("server")
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	base := read("# note\n[server]\nhost = \"a\"\nport = \"1\"\n")
	if !reflect.DeepEqual(base, read("[server]\nport = '1'\nhost = 'a'\n")) {
		t.Fatal("formatting counted as a change")
	}
	if reflect.DeepEqual(base, read("[server]\nport = '2'\nhost = 'a'\n")) {
		t.Fatal("value change not detected")
	}
}

func TestWithChangedKeepsResultFields(t *testing.T) {
	data, err := json.Marshal(withChanged{result: struct {
		Status string `json:"status"`
	}{"completed"}, changed: true})
	if err != nil || string(data) != `{"status":"completed","changed":true}` {
		t.Fatalf("%s %v", data, err)
	}
}
