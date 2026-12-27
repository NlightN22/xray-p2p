package bootstrapapply

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

func TestRejectedConfigurationIsRetriedOnlyOnServiceStart(t *testing.T) {
	t.Setenv("XP2P_CONFIG_ROOT", t.TempDir())
	t.Setenv("XP2P_LOG_ROOT", t.TempDir())
	boot, err := Boot(apply.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	desired, err := config.DesiredConfigPathForRole(apply.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(desired), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desired, []byte("[client]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The confirmed configuration was compiled by another build.
	publish := func(body string) {
		t.Helper()
		err := apply.ReplaceRoleLiveDir(boot.LiveDir, boot.LkgDir+".previous", map[string][]byte{
			layout.RuntimeMetaFileName: []byte(`{"version":"old"}`),
			layout.XrayConfigFileName:  []byte(body),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	publish("good")
	if err := boot.Confirm(); err != nil {
		t.Fatal(err)
	}
	publish("bad")
	for range apply.MaxBootFailures {
		boot.Finish("", apply.AsConfigError(errors.New("xray-core exited")))
	}

	seeded, err := Seed(apply.RoleClient, boot.LiveDir, "")
	if err != nil || seeded {
		t.Fatalf("restart undid the rollback: seeded=%v err=%v", seeded, err)
	}
	if _, exists, err := apply.ReadError(config.ApplyErrorPath()); err != nil || !exists {
		t.Fatalf("apply.error lost: exists=%v err=%v", exists, err)
	}

	if err := Retry(apply.RoleClient); err != nil {
		t.Fatal(err)
	}
	if _, exists, err := apply.ReadRequestForRole(config.ApplyRequestPath(), apply.RoleClient); err != nil || !exists {
		t.Fatalf("service start did not retry: exists=%v err=%v", exists, err)
	}
}
