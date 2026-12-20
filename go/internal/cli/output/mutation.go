package output

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// MutationResult is the common typed result for payload-free mutations.
type MutationResult struct {
	Status    string `json:"status"`
	Operation string `json:"operation"`
	Entity    string `json:"entity"`
	// Changed reports whether Desired inputs differ after the command.
	// It is omitted when they cannot be read.
	Changed *bool `json:"changed,omitempty"`
}

func desiredSnapshot(operation string) ([]byte, bool) {
	role, _, _ := strings.Cut(operation, " ")
	path, err := config.DesiredConfigPathForRole(role)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	return data, true
}

// WrapMutationResult publishes a typed result after the command handler succeeds.
func WrapMutationResult(
	cmd *cobra.Command,
	operation string,
	entity func(*cobra.Command, []string) string,
) {
	runE := cmd.RunE
	run := cmd.Run
	cmd.Run = nil
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		before, beforeOK := desiredSnapshot(operation)
		if runE != nil {
			if err := runE(cmd, args); err != nil {
				return err
			}
		} else if run != nil {
			run(cmd, args)
		}
		if !Enabled(cmd) {
			return nil
		}
		var changed *bool
		if after, ok := desiredSnapshot(operation); ok && beforeOK {
			value := !bytes.Equal(before, after)
			changed = &value
		}
		return SetResult(cmd, MutationResult{
			Status:    "completed",
			Operation: operation,
			Entity:    entity(cmd, args),
			Changed:   changed,
		})
	}
}
