package apply

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// WithFileLock runs fn under an OS lock on path. The lock is released when the
// process exits, so an interrupted owner never blocks the next one. The file
// itself stays in place.
func WithFileLock(ctx context.Context, path string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("apply: ensure lock directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("apply: open lock: %w", err)
	}
	defer file.Close()
	if err := lockRoleFile(ctx, file); err != nil {
		return err
	}
	defer unlockRoleFile(file)
	return fn()
}
