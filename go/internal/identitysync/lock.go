package identitysync

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

const (
	lockWarnAfter = 30 * time.Second
	lockTimeout   = 10 * time.Minute
)

type OperationLock struct {
	path            string
	warnAfter, wait time.Duration
}

// DefaultOperationLock uses a file of its own: releases up to 0.3.12 treat the
// mere existence of operation.lock as held, so it is not reused.
func DefaultOperationLock() OperationLock {
	return OperationLock{path: filepath.Join(config.IdentityStateDir(), "operation.flock"), warnAfter: lockWarnAfter, wait: lockTimeout}
}

// With runs fn while no other process runs an identity operation.
func (l OperationLock) With(ctx context.Context, fn func() error) error {
	if l.path == "" {
		return errors.New("identity operation lock path is empty")
	}
	waiting, cancel := context.WithTimeout(ctx, l.wait)
	defer cancel()
	warning := time.AfterFunc(l.warnAfter, func() {
		logging.Warn("waiting for another identity operation to finish", "lock", l.path)
	})
	defer warning.Stop()
	entered := false
	err := apply.WithFileLock(waiting, filepath.Clean(l.path), func() error {
		entered = true
		warning.Stop()
		return fn()
	})
	if !entered && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("another identity operation is still running after %s", l.wait)
	}
	return err
}
