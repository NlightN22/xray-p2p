//go:build xray_smoke

package xrayapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/proxy"
	"google.golang.org/protobuf/encoding/protowire"
)

// A policy switch must change new connections only: the running core keeps its
// open connections and applies source, port and geodata conditions as Xray does.
func TestBundledXrayReplaceRoutingRules(t *testing.T) {
	xrayPath := bundledXrayPath(t)
	workDir := t.TempDir()
	writeSmokeGeodata(t, workDir)
	echoPort := startEchoServer(t)
	apiAddress, socksPort := freeTCPAddress(t), freeTCPPort(t)

	configPath := filepath.Join(workDir, "replace.json")
	data, err := json.Marshal(map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"api": map[string]any{"tag": "api", "listen": apiAddress, "services": []string{"RoutingService"}},
		"inbounds": []any{map[string]any{
			"tag": "socks-in", "listen": "127.0.0.1", "port": socksPort,
			"protocol": "socks", "settings": map[string]any{"auth": "noauth"},
		}},
		"outbounds": []any{
			map[string]any{"tag": "block", "protocol": "blackhole"},
			map[string]any{"tag": "direct", "protocol": "freedom"},
		},
		"routing": map[string]any{"rules": []any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, xrayPath, "run", "-config", configPath)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+workDir)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start xray: %v", err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	waitForSmokeAPI(t, apiAddress, &stdout, &stderr)
	client, err := Dial(context.Background(), apiAddress, 3*time.Second)
	if err != nil {
		t.Fatalf("dial xray API: %v", err)
	}
	defer client.Close()
	client.geodataRouting = true

	rules := func(selected string) []map[string]any {
		return []map[string]any{
			{"type": "field", "ruleTag": "other-lan", "source": []any{"10.0.0.0/8"}, "outboundTag": "block"},
			{"type": "field", "ruleTag": "not-test", "ip": []any{"!geoip:test"}, "outboundTag": "block"},
			{"type": "field", "ruleTag": "by-name", "domain": []any{"geosite:test"}, "outboundTag": selected},
			{"type": "field", "ruleTag": "policy", "source": []any{"127.0.0.0/8"}, "port": float64(echoPort),
				"ip": []any{"geoip:test"}, "outboundTag": selected},
			{"type": "field", "ruleTag": "catch-all", "port": "1-65535", "outboundTag": "block"},
		}
	}
	replace := func(selected string) {
		t.Helper()
		if err := client.ReplaceRules(context.Background(), rules(selected)); err != nil {
			t.Fatalf("replace rules: %v\n%s", err, stderr.String())
		}
		running, err := client.ListRules(context.Background())
		if err != nil || len(running) != 5 || running[3].RuleTag != "policy" || running[3].Tag != selected {
			t.Fatalf("running rules = %+v, err = %v", running, err)
		}
	}
	dialer, err := proxy.SOCKS5("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(socksPort)), nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	dial := func(host string) net.Conn {
		t.Helper()
		conn, err := dialer.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(echoPort)))
		if err != nil {
			t.Fatalf("socks dial: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	replace("direct")
	established := dial("127.0.0.1")
	for name, conn := range map[string]net.Conn{"ip": established, "domain": dial("localhost")} {
		if !echoes(conn) {
			t.Fatalf("%s rule did not route to direct\n%s", name, stderr.String())
		}
	}
	replace("block")
	if echoes(dial("127.0.0.1")) || echoes(dial("localhost")) {
		t.Fatal("new connections still use the previous outbound")
	}
	if !echoes(established) {
		t.Fatal("the established connection did not survive the replacement")
	}
	replace("direct")
	if !echoes(dial("127.0.0.1")) {
		t.Fatal("switching back did not restore the route")
	}
}

func echoes(conn net.Conn) bool {
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		return false
	}
	reply := make([]byte, 4)
	_, err := io.ReadFull(conn, reply)
	return err == nil && string(reply) == "ping"
}

func startEchoServer(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

// writeSmokeGeodata writes minimal GeoIPList and GeoSiteList files.
func writeSmokeGeodata(t *testing.T, dir string) {
	t.Helper()
	cidr := appendRoutingMessage(nil, 1, []byte{127, 0, 0, 1})
	cidr = protowire.AppendVarint(protowire.AppendTag(cidr, 2, protowire.VarintType), 32)
	geoip := appendRoutingMessage(appendRoutingString(nil, 1, "TEST"), 2, cidr)
	domain := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 3) // Full
	domain = appendRoutingString(domain, 2, "localhost")
	geosite := appendRoutingMessage(appendRoutingString(nil, 1, "TEST"), 2, domain)
	for name, entry := range map[string][]byte{"geoip.dat": geoip, "geosite.dat": geosite} {
		if err := os.WriteFile(filepath.Join(dir, name), appendRoutingMessage(nil, 1, entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
