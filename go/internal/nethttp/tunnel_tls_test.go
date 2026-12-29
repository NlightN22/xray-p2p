package nethttp

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTunnelTLSSendsNoNameAndStillVerifiesIt(t *testing.T) {
	names := make(chan string, 4)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		names <- hello.ServerName
		return nil, nil
	}}
	server.StartTLS()
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	for name, valid := range map[string]bool{"example.com": true, "other.invalid": false} {
		client := NewClient(ClientOptions{TLSConfig: TunnelTLS(&tls.Config{ServerName: name, RootCAs: roots})})
		req, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		if (err == nil) != valid {
			t.Fatalf("name %q: error = %v", name, err)
		}
		if sent := <-names; sent != "" {
			t.Fatalf("name %q: SNI = %q, want none", name, sent)
		}
		if err := client.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
