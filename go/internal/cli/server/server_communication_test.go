package servercmd

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/deploy/spec"
	"github.com/NlightN22/xray-p2p/go/internal/server"

	clishared "github.com/NlightN22/xray-p2p/go/internal/cli/common"
)

func busyCommunicationPort(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XP2P_CONFIG_ROOT", root)
	t.Setenv("XP2P_LOG_ROOT", root)
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	original := serverInstallFunc
	t.Cleanup(func() { serverInstallFunc = original })
	serverInstallFunc = func(context.Context, server.InstallOptions) error {
		t.Fatal("installation started despite the busy communication port")
		return nil
	}
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

func TestServerInstallRejectsBusyCommunicationPort(t *testing.T) {
	port := busyCommunicationPort(t)
	cfg, err := config.Load(config.Options{AllowInvalid: true})
	if err != nil {
		t.Fatal(err)
	}
	code := runServerInstall(context.Background(), cfg, serverInstallCommandOptions{
		Path: t.TempDir(), ConfigDir: "config-server", Host: "edge.example", CommunicationPort: port,
	})
	if code == 0 {
		t.Fatal("install succeeded")
	}
}

func TestDeployRejectsBusyCommunicationPort(t *testing.T) {
	port := busyCommunicationPort(t)
	original := deployInstallPresentFunc
	t.Cleanup(func() { deployInstallPresentFunc = original })
	deployInstallPresentFunc = func(clishared.InstallRole, string, string) (bool, error) { return false, nil }

	var reply bytes.Buffer
	rw := bufio.NewReadWriter(bufio.NewReader(strings.NewReader("")), bufio.NewWriter(&reply))
	(&deployServer{}).proceedInstall(context.Background(), nil, rw, nil, spec.Manifest{
		Host: "10.0.0.1", InstallDir: t.TempDir(), TrojanPassword: "secret", CommunicationPort: port,
	})
	_ = rw.Flush()
	if !strings.HasPrefix(reply.String(), "ERR ") || !strings.Contains(reply.String(), port) {
		t.Fatalf("unexpected reply %q", reply.String())
	}
}
