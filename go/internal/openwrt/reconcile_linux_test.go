//go:build linux

package openwrt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTools installs logging stand-ins for the OpenWrt commands.
func fakeTools(t *testing.T, scripts map[string]string) func() string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	for name, body := range scripts {
		script := "#!/bin/sh\necho \"" + name + " $*\" >>" + log + "\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return func() string {
		data, _ := os.ReadFile(log)
		_ = os.Remove(log)
		return string(data)
	}
}

func TestResumeInterface(t *testing.T) {
	for _, tc := range []struct {
		name, uci, ubus string
		ifup            bool
	}{
		{"healthy", "", `echo '{"autostart": true}'`, false},
		{"staged", "echo network.xp2pc.proto=static", "exit 0", true},
		{"foreign staged only", "echo network.wan.proto=dhcp", `echo '{"autostart": true}'`, false},
		{"own and foreign staged", "echo network.xp2pc.proto=static; echo network.wan.proto=dhcp", `echo '{"autostart": true}'`, false},
		{"unknown to netifd", "", "exit 4", true},
		{"stopped", "", `echo '{"autostart": false}'`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := fakeTools(t, map[string]string{"uci": tc.uci, "ubus": tc.ubus, "ifup": ""})
			if err := resumeInterface(context.Background(), "xp2pc"); err != nil {
				t.Fatal(err)
			}
			got := calls()
			if strings.Contains(got, "ifup xp2pc") != tc.ifup {
				t.Fatalf("calls:\n%s", got)
			} else if strings.Contains(got, "uci commit") != (tc.name == "staged") {
				t.Fatalf("unexpected commit:\n%s", got)
			}
		})
	}
}

func TestTableName(t *testing.T) {
	previous := rtTablesPath
	t.Cleanup(func() { rtTablesPath = previous })
	rtTablesPath = filepath.Join(t.TempDir(), "rt_tables")
	if err := os.WriteFile(rtTablesPath, []byte("# tables\n200 pbr_wan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{"": "main", "254": "main", "200": "pbr_wan", "201": "201"} {
		if got := tableName(in); got != want {
			t.Errorf("tableName(%q) = %q, want %q", in, got, want)
		}
	}
}
