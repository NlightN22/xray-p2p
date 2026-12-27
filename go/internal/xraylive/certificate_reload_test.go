package xraylive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
	"github.com/NlightN22/xray-p2p/go/internal/layout"
	"github.com/NlightN22/xray-p2p/go/internal/runtimeapply"
)

const reloadConfig = `{"api":{"tag":"api","listen":"127.0.0.1:62999"},"inbounds":[
 {"tag":"tunnel","listen":"0.0.0.0","port":58443,"protocol":"trojan",
  "settings":{"clients":[{"email":"a@example.test","password":"secret"}]},
  "streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"certificates":[{"certificateFile":"CERT","keyFile":"KEY"}]}}},
 {"tag":"local","listen":"127.0.0.1","port":1080,"protocol":"socks","settings":{}}]}`

type reloadApplier struct {
	calls   []string
	present map[string]bool
	addErr  error
}

func (a *reloadApplier) AddInbound(_ context.Context, inbound map[string]any) error {
	tag := inbound["tag"].(string)
	a.calls = append(a.calls, "add "+tag)
	if err := a.addErr; err != nil {
		a.addErr = nil
		return err
	}
	a.present[tag] = true
	return nil
}

func (a *reloadApplier) RemoveInbound(_ context.Context, tag string) error {
	a.calls = append(a.calls, "remove "+tag)
	delete(a.present, tag)
	return nil
}

func (a *reloadApplier) ListInboundTags(context.Context) ([]string, error) {
	var tags []string
	for tag := range a.present {
		tags = append(tags, tag)
	}
	return tags, nil
}

func TestReloadCertificate(t *testing.T) {
	cases := []struct {
		name      string
		file      string
		candidate string
		addErr    error
		verifyErr error
		result    RuntimeApplyResult
		calls     string
		restored  bool
		applyErr  bool
	}{
		{name: "applied", file: "CERT", result: RuntimeApplyApplied, calls: "remove tunnel,add tunnel"},
		{name: "add fails", file: "CERT", addErr: errors.New("boom"), result: RuntimeApplyFailed, restored: true, applyErr: true},
		{name: "verification fails", file: "CERT", verifyErr: errors.New("old"), result: RuntimeApplyFailed,
			calls: "remove tunnel,add tunnel,remove tunnel,add tunnel", restored: true, applyErr: true},
		{name: "no inbound serves it", file: "OTHER", result: RuntimeApplyServiceLayerRequired},
		{name: "unapplied changes", file: "CERT", candidate: `{"inbounds":[]}`, result: RuntimeApplyFailed, restored: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			live := filepath.Join(dir, "live")
			if err := os.MkdirAll(live, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(live, layout.XrayConfigFileName)
			certFile := filepath.ToSlash(filepath.Join(dir, "CERT"))
			keyFile := filepath.ToSlash(filepath.Join(dir, "KEY"))
			for _, file := range []string{certFile, keyFile} {
				if err := os.WriteFile(file, []byte("pem"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			config := strings.NewReplacer(`"CERT"`, `"`+certFile+`"`, `"KEY"`, `"`+keyFile+`"`).Replace(reloadConfig)
			if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			candidate := config
			if tc.candidate != "" {
				candidate = tc.candidate
			}
			applier := &reloadApplier{present: map[string]bool{"tunnel": true, "local": true}, addErr: tc.addErr}
			restored := false
			opts := Options{
				Role: apply.RoleServer, LiveDir: live, PreviousDir: filepath.Join(dir, "lkg"),
				RequestPath: filepath.Join(dir, "apply.request"), ErrorPath: filepath.Join(dir, "apply.error"),
				NewInbound: func(context.Context, string) (runtimeapply.InboundApplier, func() error, error) {
					return applier, nil, nil
				},
			}
			result, err := ReloadCertificate(context.Background(), opts, CertificateReload{
				CertificateFile: filepath.Join(dir, tc.file),
				Artifacts:       Artifacts{XrayJSON: []byte(candidate), MetaJSON: []byte(`{}`)},
				Restore:         func() error { restored = true; return nil },
				Verify:          func(context.Context, []map[string]any) error { return tc.verifyErr },
			})
			if result != tc.result || (err != nil) != (tc.result == RuntimeApplyFailed) {
				t.Fatalf("result = %s, err = %v", result, err)
			}
			if got := strings.Join(applier.calls, ","); tc.calls != "" && got != tc.calls {
				t.Fatalf("calls = %s", got)
			}
			if !applier.present["tunnel"] || !applier.present["local"] {
				t.Fatalf("inbounds lost: %v", applier.present)
			}
			if restored != tc.restored {
				t.Fatalf("restored = %v", restored)
			}
			if _, statErr := os.Stat(opts.ErrorPath); (statErr == nil) != tc.applyErr {
				t.Fatalf("apply.error: %v", statErr)
			}
		})
	}
}
