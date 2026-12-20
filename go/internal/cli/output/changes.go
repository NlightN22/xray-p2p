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
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

const annotationTrackedRole = "xp2p.output.tracked_role"

// TrackChanges marks the commands of a role whose JSON result reports
// "changed": whether they altered the persistent XP2P configuration.
func TrackChanges(root *cobra.Command, role string, paths []string) {
	for _, path := range paths {
		cmd, rest, err := root.Find(strings.Fields(path))
		if err != nil || len(rest) != 0 || cmd == root {
			panic("change-tracked command " + role + " " + path + " is not registered")
		}
		if cmd.Annotations == nil {
			cmd.Annotations = make(map[string]string)
		}
		cmd.Annotations[annotationTrackedRole] = role
	}
}

// Tracked reports whether TrackChanges marked the command.
func Tracked(cmd *cobra.Command) bool {
	return cmd != nil && cmd.Annotations[annotationTrackedRole] != ""
}

// ApplyChangeTracking wraps a marked command. It must run after every other
// decorator that publishes a result.
func ApplyChangeTracking(cmd *cobra.Command) {
	if !Tracked(cmd) || cmd.RunE == nil {
		return
	}
	role := cmd.Annotations[annotationTrackedRole]
	runE := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !Enabled(cmd) {
			return runE(cmd, args)
		}
		root := config.ConfigRoot()
		if flag := cmd.Flags().Lookup("config-root"); flag != nil && strings.TrimSpace(flag.Value.String()) != "" {
			root = strings.TrimSpace(flag.Value.String())
		}
		before, beforeErr := configState(role, root)
		if err := runE(cmd, args); err != nil {
			return err
		}
		after, afterErr := configState(role, root)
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
func configState(role, root string) (map[string]any, error) {
	name, err := config.RoleConfigFileName(role)
	if err != nil {
		return nil, err
	}
	paths := []string{filepath.Join(root, name)}
	stateRoot := filepath.Join(root, layout.StateDirName)
	// The role directory holds extension snippets and other restored files.
	directories := []string{filepath.Join(root, "config-"+role)}
	if role == "server" {
		directories = append(directories,
			filepath.Join(stateRoot, "identity"), filepath.Join(root, "tls", "server"))
	} else {
		directories = append(directories, filepath.Join(stateRoot, "subscriptions"))
	}
	for _, directory := range directories {
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && !strings.HasSuffix(path, ".lock") {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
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
		if filepath.Base(filepath.Dir(path)) == "identity" {
			dropSyncBookkeeping(parsed)
		}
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

// dropSyncBookkeeping removes what every identity sync rewrites even when the
// directory did not change.
func dropSyncBookkeeping(state map[string]any) {
	delete(state, "status")
	delete(state, "transaction")
	for _, key := range []string{"current", "pending"} {
		if generation, ok := state[key].(map[string]any); ok {
			delete(generation, "id")
		}
	}
}
