package apply

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// WithRoleLock serializes Desired and Live writers for one role. The OS lock
// is released automatically if the process exits.
func WithRoleLock(ctx context.Context, stateRoot, role string, fn func() error) error {
	normalized := strings.TrimSpace(strings.ToLower(role))
	if normalized == "" || normalized == RoleAny {
		return fmt.Errorf("apply: concrete role is required")
	}
	return WithFileLock(ctx, filepath.Join(filepath.Clean(stateRoot), "locks", normalized+".lock"), fn)
}
