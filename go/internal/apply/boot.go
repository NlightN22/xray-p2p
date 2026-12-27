package apply

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/configio"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

// ConfirmWindow is how long xray must run unchanged configuration before it
// becomes the last known good one.
var ConfirmWindow = 5 * time.Minute

// MaxBootFailures is how many failures in a row reject an unconfirmed configuration.
const MaxBootFailures = 3

// ConfigError marks a failure that the configuration itself may have caused.
type ConfigError struct{ Err error }

func (e ConfigError) Error() string { return e.Err.Error() }

func (e ConfigError) Unwrap() error { return e.Err }

// AsConfigError marks err as a possible configuration failure.
func AsConfigError(err error) error {
	if err == nil {
		return nil
	}
	return ConfigError{Err: err}
}

// Boot tracks whether the Live configuration of a role has proven itself.
// The last known good directory holds confirmed configuration only.
type Boot struct {
	Role      string
	StateRoot string
	LiveDir   string
	LkgDir    string
	ErrorPath string
	AuditPath string
}

type bootState struct {
	Digest   string `json:"digest,omitempty"`
	Failures int    `json:"failures,omitempty"`
	Rejected bool   `json:"rejected,omitempty"`
}

// Finish records the outcome of a run. After MaxBootFailures failures in a row
// it restores the confirmed configuration over an unconfirmed one.
func (b Boot) Finish(requestID string, runErr error) {
	if runErr == nil || errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return
	}
	if requestID != "" {
		b.writeError(requestID, runErr)
	}
	var configErr ConfigError
	if !errors.As(runErr, &configErr) {
		return
	}
	if err := b.locked(func() error { return b.fail(requestID, runErr) }); err != nil {
		logging.Warn("configuration failure was not recorded", "role", b.Role, "err", err)
	}
}

func (b Boot) fail(requestID string, reason error) error {
	live, err := dirDigest(b.LiveDir)
	if err != nil {
		return err
	}
	lkg, err := dirDigest(b.LkgDir)
	if err != nil {
		return err
	}
	if live == "" || lkg == "" || live == lkg {
		return nil
	}
	state := b.load()
	if state.Digest != live {
		state = bootState{Digest: live}
	}
	state.Failures++
	if state.Failures < MaxBootFailures {
		logging.Warn("unconfirmed configuration failed", "role", b.Role, "failures", state.Failures, "limit", MaxBootFailures)
		return b.save(state)
	}
	if err := replaceSnapshot(b.LkgDir, b.LiveDir); err != nil {
		return err
	}
	logging.Warn("configuration rejected; last confirmed one restored", "role", b.Role, "err", reason)
	if requestID == "" {
		requestID = "rejected-" + live[:12]
	}
	b.writeError(requestID, reason)
	return b.save(bootState{Rejected: true})
}

// Confirm saves the Live configuration as the last known good one.
func (b Boot) Confirm() error { return b.confirm("") }

// confirm ignores a Live configuration other than the expected digest, so that
// one published after the window was measured is not confirmed with it.
func (b Boot) confirm(expected string) error {
	return b.locked(func() error {
		live, err := dirDigest(b.LiveDir)
		if err != nil || live == "" || (expected != "" && live != expected) {
			return err
		}
		lkg, err := dirDigest(b.LkgDir)
		if err != nil || live == lkg {
			return err
		}
		if err := replaceSnapshot(b.LiveDir, b.LkgDir); err != nil {
			return err
		}
		logging.Info("configuration confirmed", "role", b.Role)
		return b.save(bootState{})
	})
}

// Watch confirms the Live configuration once it has stayed unchanged for
// ConfirmWindow. Cancel ctx when xray stops, then call the returned function.
func (b Boot) Watch(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	window := ConfirmWindow
	go func() {
		defer close(done)
		ticker := time.NewTicker(max(window/10, time.Millisecond))
		defer ticker.Stop()
		var digest string
		var since time.Time
		for {
			current, err := dirDigest(b.LiveDir)
			switch {
			case err != nil || current != digest:
				digest, since = current, time.Now()
			case time.Since(since) >= window && ctx.Err() == nil:
				if err := b.confirm(digest); err != nil {
					logging.Warn("configuration confirmation failed", "role", b.Role, "err", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// Rejected reports whether a rejected configuration still awaits its retry.
func (b Boot) Rejected() bool { return b.load().Rejected }

// TakeRejected reports, once, that a configuration was rejected.
func (b Boot) TakeRejected() (bool, error) {
	state := b.load()
	if !state.Rejected {
		return false, nil
	}
	state.Rejected = false
	return true, b.save(state)
}

func (b Boot) locked(fn func() error) error {
	return WithRoleLock(context.Background(), b.StateRoot, b.Role, fn)
}

func (b Boot) writeError(requestID string, reason error) {
	if err := WriteError(b.ErrorPath, ErrorMarker{RequestID: requestID, Role: b.Role, Reason: reason.Error()}, b.AuditPath); err != nil {
		logging.Warn("apply error write failed", "role", b.Role, "err", err)
	}
}

func (b Boot) statePath() string { return b.LkgDir + ".json" }

func (b Boot) load() bootState {
	var state bootState
	data, err := os.ReadFile(b.statePath())
	if err == nil && json.Unmarshal(data, &state) != nil {
		return bootState{}
	}
	return state
}

func (b Boot) save(state bootState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return configio.WriteBytes(b.statePath(), data, configio.WriteOptions{AuditPath: b.AuditPath, IgnoreAuditErrors: true})
}

// dirDigest hashes the configuration in a snapshot directory; a missing one has
// no digest. State that changes while the configuration runs is left out.
func dirDigest(dir string) (string, error) {
	files, err := listFilesInDir(dir)
	if err != nil || len(files) == 0 {
		return "", err
	}
	hash := sha256.New()
	for _, name := range files {
		if name == layout.ClientEndpointSelectorStateFileName || name == layout.ClientEndpointSelectorJournalFileName {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", fmt.Errorf("apply: hash %s: %w", name, err)
		}
		if name == layout.RuntimeMetaFileName {
			data = withoutCompileTime(data)
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", filepath.ToSlash(name), len(data))
		hash.Write(data)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// withoutCompileTime drops the timestamps every compilation renews.
func withoutCompileTime(data []byte) []byte {
	var meta map[string]any
	if json.Unmarshal(data, &meta) != nil {
		return data
	}
	delete(meta, "compiled_at")
	control, _ := meta["control"].(map[string]any)
	if subscription, ok := control["subscription"].(map[string]any); ok {
		delete(subscription, "issued_at")
		delete(subscription, "valid_until")
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return data
	}
	return out
}
