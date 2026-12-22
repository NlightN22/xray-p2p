package server

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestReloadingCertificateFollowsTheFiles(t *testing.T) {
	certPath, keyPath := createTestCertificateFiles(t, t.TempDir(), "old.example")
	get := reloadingCertificate(certPath, keyPath)
	read := func() []byte {
		t.Helper()
		pair, err := get(nil)
		if err != nil {
			t.Fatal(err)
		}
		return pair.Certificate[0]
	}
	touch := func(offset time.Duration) {
		t.Helper()
		at := time.Now().Add(offset)
		for _, path := range []string{certPath, keyPath} {
			if err := os.Chtimes(path, at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	first := read()

	newCert, newKey := createTestCertificateFiles(t, t.TempDir(), "new.example")
	for from, to := range map[string]string{newCert: certPath, newKey: keyPath} {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	touch(time.Minute)
	second := read()
	if bytes.Equal(first, second) {
		t.Fatal("replaced certificate is not served")
	}

	if err := os.WriteFile(certPath, []byte("half written"), 0o600); err != nil {
		t.Fatal(err)
	}
	touch(2 * time.Minute)
	if !bytes.Equal(read(), second) {
		t.Fatal("unreadable pair must keep the previous certificate")
	}
}
