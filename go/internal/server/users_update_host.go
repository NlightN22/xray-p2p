//go:build windows || linux

package server

import (
	"context"
	"fmt"
	"github.com/NlightN22/xray-p2p/go/internal/identity"
	"strings"
)

// UpdateUser updates only the selected Trojan user email/password fields.
func UpdateUser(ctx context.Context, opts UpdateUserOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	userID := strings.TrimSpace(opts.UserID)
	if userID == "" {
		return errUserIDRequired
	}
	if !opts.NewUserSet && !opts.PasswordSet {
		return fmt.Errorf("at least one of new user id or password is required")
	}
	newUserID := strings.TrimSpace(opts.NewUserID)
	if opts.NewUserSet && newUserID == "" {
		return errUserIDRequired
	}
	if opts.NewUserSet && identity.IsManagedUserLabel(newUserID) {
		return fmt.Errorf("user identifier with reserved idp- prefix is not allowed")
	}
	password := strings.TrimSpace(opts.Password)
	if opts.PasswordSet && password == "" {
		return errPasswordRequired
	}

	configPath := pendingConfigPath()
	doc, err := loadServerStateDoc(configPath)
	if err != nil {
		return err
	}
	desired, err := loadServerDesiredConfigFromPath(configPath)
	if err != nil {
		return err
	}

	found := -1
	for idx := range desired.Users {
		if strings.EqualFold(strings.TrimSpace(desired.Users[idx].Email), userID) {
			found = idx
			continue
		}
		if opts.NewUserSet && strings.EqualFold(strings.TrimSpace(desired.Users[idx].Email), newUserID) {
			return fmt.Errorf("user %s already exists", newUserID)
		}
	}
	if found < 0 {
		return fmt.Errorf("user %s not found", userID)
	}
	if opts.NewUserSet && desired.Users[found].ManagedByIdentity {
		return fmt.Errorf("managed identity user label cannot be renamed")
	}

	if opts.NewUserSet {
		desired.Users[found].Email = newUserID
		if err := moveSubscriptionToken(doc, userID, newUserID); err != nil {
			return err
		}
	}
	if opts.PasswordSet {
		desired.Users[found].Password = password
	}
	setServerUsers(doc, desired.Users)
	return commitServerRuntimeDoc(ctx, doc)
}
