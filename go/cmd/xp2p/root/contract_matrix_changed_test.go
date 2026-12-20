package root

import (
	"encoding/json"
	"testing"

	clioutput "github.com/NlightN22/xray-p2p/go/internal/cli/output"
)

// Every change-tracked command with a contract case must publish the field.
func TestTrackedCommandsReportChanged(t *testing.T) {
	root := NewCommand()
	for path, scenario := range buildContractCaseRegistry() {
		cmd, _, err := root.Find(append([]string(nil), scenario.success...))
		if err != nil || scenario.coverage != contractCovered || !clioutput.Tracked(cmd) {
			continue
		}
		t.Run(path, func(t *testing.T) {
			scenario.setup(t, "success")
			execution := executeContractCase(scenario.success, false)
			var envelope struct {
				Result map[string]any `json:"result"`
			}
			if err := json.Unmarshal([]byte(execution.stdout), &envelope); err != nil {
				t.Fatalf("%v: %q %q", err, execution.stdout, execution.stderr)
			}
			if _, ok := envelope.Result["changed"].(bool); !ok {
				t.Fatalf("changed is missing: %v", envelope.Result)
			}
		})
	}
}
