package apply

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testBoot(t *testing.T) Boot {
	t.Helper()
	root := t.TempDir()
	return Boot{
		Role:      RoleClient,
		StateRoot: root,
		LiveDir:   filepath.Join(root, "live", "client"),
		LkgDir:    filepath.Join(root, "lkg", "client"),
		ErrorPath: filepath.Join(root, "apply.error"),
	}
}

func publish(t *testing.T, b Boot, body string) {
	t.Helper()
	if err := ReplaceRoleLiveDir(b.LiveDir, b.LkgDir+".previous", map[string][]byte{"xray.json": []byte(body)}); err != nil {
		t.Fatal(err)
	}
}

func assertLive(t *testing.T, b Boot, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(b.LiveDir, "xray.json"))
	if err != nil || string(got) != want {
		t.Fatalf("live = %q, %v; want %q", got, err, want)
	}
}

func confirmed(t *testing.T) Boot {
	t.Helper()
	b := testBoot(t)
	publish(t, b, "good")
	if err := b.Confirm(); err != nil {
		t.Fatal(err)
	}
	return b
}

var crash = AsConfigError(errors.New("xray-core exited"))

func TestBootRestoresConfirmedAfterRepeatedFailures(t *testing.T) {
	b := confirmed(t)
	publish(t, b, "bad")
	for i := 1; i < MaxBootFailures; i++ {
		b.Finish("", crash)
		assertLive(t, b, "bad")
	}
	b.Finish("", crash)
	assertLive(t, b, "good")
	if _, exists, err := ReadError(b.ErrorPath); err != nil || !exists {
		t.Fatalf("apply.error: exists=%v err=%v", exists, err)
	}
	if rejected, err := b.TakeRejected(); err != nil || !rejected {
		t.Fatalf("rejected=%v err=%v", rejected, err)
	}
	if rejected, _ := b.TakeRejected(); rejected {
		t.Fatal("rejection reported twice")
	}
}

func TestBootKeepsConfirmedConfigurationAfterCrash(t *testing.T) {
	b := confirmed(t)
	publish(t, b, "new")
	if err := b.Confirm(); err != nil {
		t.Fatal(err)
	}
	for range MaxBootFailures + 1 {
		b.Finish("", crash)
	}
	assertLive(t, b, "new")
}

func TestBootIgnoresFailuresOutsideTheConfiguration(t *testing.T) {
	b := confirmed(t)
	publish(t, b, "new")
	for range MaxBootFailures + 1 {
		b.Finish("request", errors.New("download failed"))
		b.Finish("", AsConfigError(context.Canceled))
	}
	assertLive(t, b, "new")
}

func TestBootCountsFailuresPerConfiguration(t *testing.T) {
	b := confirmed(t)
	publish(t, b, "first")
	for i := 1; i < MaxBootFailures; i++ {
		b.Finish("", crash)
	}
	publish(t, b, "second")
	b.Finish("", crash)
	assertLive(t, b, "second")
}

func TestBootWithoutConfirmedConfigurationKeepsLive(t *testing.T) {
	b := testBoot(t)
	publish(t, b, "first")
	for range MaxBootFailures + 1 {
		b.Finish("", crash)
	}
	assertLive(t, b, "first")
}

func TestBootWatchConfirmsStableConfiguration(t *testing.T) {
	window := ConfirmWindow
	t.Cleanup(func() { ConfirmWindow = window })
	b := confirmed(t)
	publish(t, b, "new")

	ConfirmWindow = time.Hour
	b.Watch(context.Background())()
	lkg := filepath.Join(b.LkgDir, "xray.json")
	if got, _ := os.ReadFile(lkg); string(got) != "good" {
		t.Fatalf("confirmed before the window: %q", got)
	}

	ConfirmWindow = 50 * time.Millisecond
	stop := b.Watch(context.Background())
	defer stop()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got, _ := os.ReadFile(lkg); string(got) == "new" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("configuration was not confirmed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestBootDigestIgnoresRuntimeState(t *testing.T) {
	b := confirmed(t)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(b.LiveDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	digest := func() string {
		t.Helper()
		value, err := dirDigest(b.LiveDir)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	write("runtime.json", `{"version":"1","compiled_at":"a"}`)
	before := digest()
	write("endpoint-selector.json", `{"revision":2}`)
	write("endpoint-selector.journal.json", `{"revision":2}`)
	write("runtime.json", `{"version":"1","compiled_at":"b"}`)
	if digest() != before {
		t.Fatal("runtime state changed the digest")
	}
	write("runtime.json", `{"version":"2","compiled_at":"b"}`)
	if digest() == before {
		t.Fatal("configuration change kept the digest")
	}
}

func TestBootDoesNotConfirmAReplacedConfiguration(t *testing.T) {
	b := confirmed(t)
	publish(t, b, "measured")
	measured, err := dirDigest(b.LiveDir)
	if err != nil {
		t.Fatal(err)
	}
	publish(t, b, "newer")
	if err := b.confirm(measured); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(b.LkgDir, "xray.json")); string(got) != "good" {
		t.Fatalf("lkg = %q", got)
	}
}
