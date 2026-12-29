package identitysync

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOperationLockSurvivesLeftoversAndTimesOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity", "operation.flock")
	lock := OperationLock{path: path, warnAfter: time.Millisecond, wait: 200 * time.Millisecond}
	if err := lock.With(context.Background(), func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	// The file of a finished or killed owner stays and must not block.
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	held, done := make(chan struct{}), make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- lock.With(context.Background(), func() error { close(held); <-done; return nil })
	}()
	<-held
	err := lock.With(context.Background(), func() error { t.Error("second owner entered"); return nil })
	close(done)
	if err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("err = %v", err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}
