package server

import (
	"context"
	"errors"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/ha"
	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
)

func commitHARuntimeDoc(ctx context.Context, doc map[string]any, generation ha.Generation) error {
	if len(generation.IdentityACL) == 0 {
		return commitServerRuntimeDoc(ctx, doc)
	}
	return apply.WithRoleLock(ctx, config.StateRoot(), apply.RoleServer, func() error {
		store := identitysync.DefaultStore()
		previous, err := store.Load()
		if err != nil {
			return err
		}
		candidate, err := haIdentityCandidate(previous, generation.IdentityACL, generation.Provisioned)
		if err != nil {
			return err
		}
		artifacts, err := compileServerRuntimeCandidateWithIdentity(doc, candidate)
		if err != nil {
			return err
		}
		_, err = commitServerRuntimeArtifactsLocked(ctx, artifacts, func() error {
			return persistHAIdentityDesired(store, previous, candidate, func() error {
				return writeServerStateDoc(pendingConfigPath(), doc)
			})
		})
		return err
	})
}

func persistHAIdentityDesired(store identitysync.Store, previous, candidate identitysync.State, persistDesired func() error) error {
	if err := store.Save(candidate); err != nil {
		return err
	}
	if err := persistDesired(); err != nil {
		return errors.Join(err, store.Save(previous))
	}
	return nil
}
