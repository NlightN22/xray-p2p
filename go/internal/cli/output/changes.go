package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml"
	"github.com/spf13/cobra"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// TrackChanges adds "changed" to the JSON result of the listed commands of a
// role: whether the command altered the persistent XP2P configuration.
func TrackChanges(root *cobra.Command, role string, paths []string) {
	for _, path := range paths {
		cmd, rest, err := root.Find(strings.Fields(path))
		if err != nil || len(rest) != 0 || cmd == root || cmd.RunE == nil {
			panic("change-tracked command " + role + " " + path + " is not registered")
		}
		track(cmd, role)
	}
}

func track(cmd *cobra.Command, role string) {
	runE := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !Enabled(cmd) {
			return runE(cmd, args)
		}
		before, beforeErr := configState(role)
		if err := runE(cmd, args); err != nil {
			return err
		}
		after, afterErr := configState(role)
		collector, ok := cmd.Context().Value(collectorContextKey{}).(*resultCollector)
		if beforeErr != nil || afterErr != nil || !ok || collector.value == nil {
			return nil
		}
		changed := !reflect.DeepEqual(before, after)
		if result, isMutation := collector.value.(MutationResult); isMutation {
			result.Changed = &changed
			collector.value = result
		} else {
			collector.value = withChanged{result: collector.value, changed: changed}
		}
		return nil
	}
}

type withChanged struct {
	result  any
	changed bool
}

func (w withChanged) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(w.result)
	if err != nil || len(data) < 2 || data[len(data)-1] != '}' {
		return data, err
	}
	suffix := `"changed":false}`
	if w.changed {
		suffix = `"changed":true}`
	}
	if len(data) > 2 {
		suffix = "," + suffix
	}
	return append(data[:len(data)-1], suffix...), nil
}

// configState reads what a command of the role may persist. Runtime files are
// left out because a running service rewrites them on its own.
func configState(role string) (map[string]any, error) {
	desired, err := config.DesiredConfigPathForRole(role)
	if err != nil {
		return nil, err
	}
	paths := []string{desired}
	patterns := []string{filepath.Join(config.StateRoot(), "subscriptions", "*.json")}
	if role == "server" {
		patterns = []string{
			filepath.Join(config.StateRoot(), "identity", "*.json"),
			filepath.Join(config.ConfigRoot(), "tls", "server", "*"),
		}
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		paths = append(paths, matches...)
	}
	state := make(map[string]any, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		state[path] = canonicalContent(path, data)
	}
	return state, nil
}

// canonicalContent ignores formatting, comments and refresh timestamps.
func canonicalContent(path string, data []byte) any {
	var parsed map[string]any
	var err error
	switch filepath.Ext(path) {
	case ".toml":
		err = toml.Unmarshal(data, &parsed)
	case ".json":
		err = json.Unmarshal(data, &parsed)
		dropTimestamps(parsed)
	default:
		return string(bytes.TrimSpace(data))
	}
	if err != nil {
		return string(data)
	}
	return parsed
}

func dropTimestamps(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			if strings.HasSuffix(key, "_at") {
				delete(item, key)
				continue
			}
			dropTimestamps(child)
		}
	case []any:
		for _, child := range item {
			dropTimestamps(child)
		}
	}
}
