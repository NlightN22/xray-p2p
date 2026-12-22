package config

import (
	"fmt"

	"github.com/NlightN22/xray-p2p/go/internal/configio"
)

// ServerCommunication is the persisted communication port and path.
// An empty PreviousPort means that no previous values are served.
type ServerCommunication struct {
	Port         string
	Path         string
	PreviousPort string
	PreviousPath string
}

// ServerConfigured reports whether a server installation already wrote its settings.
func ServerConfigured() (bool, error) {
	configPath, err := resolveConfigPath("", "server")
	if err != nil {
		return false, err
	}
	tree, err := loadOrCreateToml(configPath)
	if err != nil {
		return false, err
	}
	for _, key := range []string{"port", "trojan_port", "communication_path"} {
		if tree.HasPath([]string{"server", key}) {
			return true, nil
		}
	}
	return false, nil
}

// UpdateServerCommunication persists the communication settings of the server.
func UpdateServerCommunication(value ServerCommunication) error {
	configPath, err := resolveConfigPath("", "server")
	if err != nil {
		return err
	}
	tree, err := loadOrCreateToml(configPath)
	if err != nil {
		return err
	}
	tree.SetPath([]string{"server", "port"}, value.Port)
	tree.SetPath([]string{"server", "communication_path"}, value.Path)
	for key, item := range map[string]string{
		"previous_communication_port": value.PreviousPort,
		"previous_communication_path": value.PreviousPath,
	} {
		path := []string{"server", key}
		if value.PreviousPort != "" {
			tree.SetPath(path, item)
		} else if tree.HasPath(path) {
			if err := tree.DeletePath(path); err != nil {
				return fmt.Errorf("config: delete %s: %w", key, err)
			}
		}
	}
	data, err := encodeToml(tree)
	if err != nil {
		return err
	}
	return configio.WriteBytes(configPath, data, configio.WriteOptions{AuditPath: AuditLogPath()})
}
