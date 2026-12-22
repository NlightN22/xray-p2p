//go:build windows || linux

package server

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVerifyServedCertificate(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := generateSelfSignedCertificate("served.test.local", certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{pair}})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
			}()
		}
	}()
	inbounds := []map[string]any{{"listen": "0.0.0.0", "port": float64(listener.Addr().(*net.TCPAddr).Port)}}
	if err := verifyServedCertificate(context.Background(), inbounds, certPath); err != nil {
		t.Fatalf("served certificate rejected: %v", err)
	}

	other := filepath.Join(dir, "other.pem")
	if err := generateSelfSignedCertificate("other.test.local", other, filepath.Join(dir, "other.key")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := verifyServedCertificate(ctx, inbounds, other); err == nil {
		t.Fatal("a different certificate passed verification")
	}
}

func TestBackupFilesRestoresPreviousState(t *testing.T) {
	dir := t.TempDir()
	existing, created := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(existing, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	restore, err := backupFiles(existing, created)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{existing, created} {
		if err := os.WriteFile(path, []byte("new"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "old" {
		t.Fatalf("existing file = %q, %v", data, err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatalf("new file was not removed: %v", err)
	}
}
