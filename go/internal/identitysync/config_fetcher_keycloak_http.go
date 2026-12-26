//go:build windows || linux

package identitysync

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	ownedhttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

const maxSCIMResponseBytes = 4 << 20

// keycloakSession owns the client and service account token of one synchronization.
type keycloakSession struct {
	ownedhttp.OwnedClient
	endpoint string
	tokenURL string
	clientID string
	secret   string
	token    string
	pageSize int
}

func newKeycloakClient(options ownedhttp.ClientOptions, insecure bool) ownedhttp.OwnedClient {
	options.TLSConfig = &tls.Config{InsecureSkipVerify: insecure} //nolint:gosec
	return ownedhttp.NewClient(options)
}

func (s *keycloakSession) authenticate(ctx context.Context) error {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {s.clientID}, "client_secret": {s.secret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := s.do(req)
	if err != nil {
		return fmt.Errorf("request access token: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("request access token: status %d", status)
	}
	var reply struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.AccessToken == "" {
		return errors.New("request access token: response has no access_token")
	}
	s.token = reply.AccessToken
	return nil
}

// get decodes one API resource, renewing the token once if it expired.
func (s *keycloakSession) get(ctx context.Context, path string, out any) error {
	for attempt := 0; ; attempt++ {
		if s.token == "" {
			if err := s.authenticate(ctx); err != nil {
				return err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.endpoint+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+s.token)
		status, body, err := s.do(req)
		if err != nil {
			return err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			s.token = ""
			continue
		}
		if status < 200 || status > 299 {
			return fmt.Errorf("scim request failed: status %d", status)
		}
		return json.Unmarshal(body, out)
	}
}

func (s *keycloakSession) do(req *http.Request) (int, []byte, error) {
	resp, err := s.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	defer ownedhttp.DrainAndClose(resp, maxSCIMResponseBytes)
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSCIMResponseBytes+1))
	if err != nil {
		return 0, nil, fmt.Errorf("read scim response: %w", err)
	}
	if len(body) > maxSCIMResponseBytes {
		return 0, nil, fmt.Errorf("scim response exceeds %d bytes", maxSCIMResponseBytes)
	}
	return resp.StatusCode, body, nil
}

func (s *keycloakSession) close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown SCIM HTTP client: %w", err)
	}
	return nil
}
