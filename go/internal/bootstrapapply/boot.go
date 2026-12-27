package bootstrapapply

import (
	"os"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
)

// Boot returns the configuration confirmation tracker of a role.
func Boot(role string) (apply.Boot, error) {
	liveDir, err := config.LiveRoleDir(role)
	if err != nil {
		return apply.Boot{}, err
	}
	lkgDir, err := config.LkgRoleDir(role)
	if err != nil {
		return apply.Boot{}, err
	}
	return apply.Boot{
		Role:      role,
		StateRoot: config.StateRoot(),
		LiveDir:   liveDir,
		LkgDir:    lkgDir,
		ErrorPath: config.ApplyErrorPath(),
		AuditPath: config.AuditLogPath(),
	}, nil
}

// Retry records a new apply request when a configuration was rejected, so that
// a service start tries Desired again.
func Retry(role string) error {
	boot, err := Boot(role)
	if err != nil {
		return err
	}
	rejected, err := boot.TakeRejected()
	if err != nil || !rejected {
		return err
	}
	if err := apply.RemoveRoleMarkers(config.ApplyRequestPath(), config.ApplyErrorPath(), role); err != nil {
		return err
	}
	req, err := apply.NewRequest(role)
	if err != nil {
		return err
	}
	return apply.WriteRequest(config.ApplyRequestPath(), req, config.AuditLogPath())
}

// Forget removes what confirmation keeps beside the last known good directory.
func Forget(role string) error {
	boot, err := Boot(role)
	if err != nil {
		return err
	}
	previous, err := config.PreviousRoleDir(role)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(previous); err != nil {
		return err
	}
	return os.RemoveAll(boot.LkgDir + ".json")
}
