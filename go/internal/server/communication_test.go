package server

import (
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

func communicationTestConfig(t *testing.T) func() config.ServerConfig {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", root)
	t.Setenv("XP2P_LOG_ROOT", root)
	return func() config.ServerConfig {
		options := config.Options{AllowInvalid: true}
		if _, err := os.Stat(config.ConfigPath("xp2p-server.toml")); err == nil {
			options.Path = config.ConfigPath("xp2p-server.toml")
		}
		cfg, err := config.Load(options)
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Server
	}
}

func TestCommunicationLifecycle(t *testing.T) {
	load := communicationTestConfig(t)
	initial, err := InitCommunication(load(), CommunicationRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if initial.Port == 62022 || initial.Path == "" {
		t.Fatalf("new installation kept defaults: %+v", initial)
	}
	if stored, err := CurrentCommunication(load()); err != nil || stored != initial {
		t.Fatalf("stored %+v, %v", stored, err)
	}
	changed, err := ChangeCommunication(load(), CommunicationRequest{Port: "31000", Path: "/"})
	if err != nil || changed != (Communication{Port: 31000}) {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	if previous := load(); previous.PreviousCommunicationPort != strconv.Itoa(initial.Port) || previous.PreviousCommunicationPath != initial.Path {
		t.Fatalf("previous values not kept: %+v", previous)
	}
	if _, err := ChangeCommunication(load(), CommunicationRequest{Port: "31001"}); err == nil {
		t.Fatal("second change must require retire")
	}
	if err := RetirePreviousCommunication(load()); err != nil {
		t.Fatal(err)
	}
	if after := load(); after.PreviousCommunicationPort != "" || after.Port != "31000" {
		t.Fatalf("after retire: %+v", after)
	}
}

func TestCommunicationExplicitDefaults(t *testing.T) {
	load := communicationTestConfig(t)
	value, err := InitCommunication(load(), CommunicationRequest{Port: "62022", Path: "/"})
	if err != nil || value != (Communication{Port: 62022}) {
		t.Fatalf("%+v, %v", value, err)
	}
	if _, err := InitCommunication(load(), CommunicationRequest{Port: "58443"}); err == nil {
		t.Fatal("tunnel port accepted")
	}
}

func TestPortListenerFollowsRuntime(t *testing.T) {
	free := func() int {
		ln, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		return ln.Addr().(*net.TCPAddr).Port
	}
	first, second := free(), free()
	rt := controlplane.Runtime{Endpoint: controlplane.Endpoint{Port: first}}
	ln, err := listenRuntimePorts(t.Context(), "1", func() (controlplane.Runtime, error) { return rt, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	listener := ln.(*portListener)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	dial := func(port int) error {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
		if err == nil {
			_ = conn.Close()
		}
		return err
	}
	moved := controlplane.Runtime{Endpoint: controlplane.Endpoint{Port: second}, Previous: &controlplane.Endpoint{Port: first}}
	load := func(value controlplane.Runtime) []string {
		return runtimePorts("1", func() (controlplane.Runtime, error) { return value, nil })
	}
	if err := listener.reconcile(load(moved)); err != nil || dial(first) != nil || dial(second) != nil {
		t.Fatalf("both ports must serve: %v", err)
	}
	moved.Previous = nil
	if err := listener.reconcile(load(moved)); err != nil || dial(second) != nil || dial(first) == nil {
		t.Fatalf("retired port still open: %v", err)
	}
}
