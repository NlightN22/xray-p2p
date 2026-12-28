// Package subscriptionpage serves a user's subscription: connection links for
// client applications and a page with QR codes for browsers.
package subscriptionpage

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

// PathPrefix precedes the secret token in a subscription URL.
const PathPrefix = "/s/"

// tokenLength is the size of the tokens identity.NewSubscriptionToken returns.
const tokenLength = 32

// Loader returns the Live subscription view; nil means disabled.
type Loader func() (*controlplane.SubscriptionAccess, error)

// URL builds the subscription address of a token.
func URL(host string, port int, token string) string {
	return "https://" + net.JoinHostPort(host, strconv.Itoa(port)) + PathPrefix + token
}

// NewHandler answers 404 to everything that is not a known token.
// Request paths carry the token and are never logged.
func NewHandler(load Loader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		token, ok := strings.CutPrefix(r.URL.Path, PathPrefix)
		// Malformed requests are refused before the runtime is read.
		if !ok || !validToken(token) {
			http.NotFound(w, r)
			return
		}
		access, err := load()
		if err != nil || access == nil {
			http.NotFound(w, r)
			return
		}
		user, ok := findUser(access.Users, token)
		if !ok {
			http.NotFound(w, r)
			return
		}
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Robots-Tag", "noindex, nofollow")
		header.Set("Vary", "Accept, Accept-Language, User-Agent")
		if !wantsPage(r) {
			// Without a title some clients name the profile after the URL, token included.
			title := user.Title
			if title == "" {
				title = user.UserLabel + "@" + access.Host
			}
			header.Set("profile-title", "base64:"+base64.StdEncoding.EncodeToString([]byte(title)))
			header.Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(appLink(r, user) + "\n"))))
			return
		}
		var page bytes.Buffer
		if err := Render(&page, Page{
			Language:     language(r.Header.Get("Accept-Language")),
			User:         user.UserLabel,
			Connection:   user.Link,
			Subscription: URL(access.Host, access.Port, token),
		}); err != nil {
			logging.Warn("subscription page rendering failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		header.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page.Bytes())
	})
}

func validToken(token string) bool {
	if len(token) != tokenLength {
		return false
	}
	for _, char := range []byte(token) {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-', char == '_':
		default:
			return false
		}
	}
	return true
}

func findUser(users []controlplane.SubscriptionUser, token string) (controlplane.SubscriptionUser, bool) {
	sum := sha256.Sum256([]byte(token))
	digest := []byte(hex.EncodeToString(sum[:]))
	var found controlplane.SubscriptionUser
	ok := false
	for _, user := range users {
		if subtle.ConstantTimeCompare(digest, []byte(user.TokenSHA256)) == 1 {
			found, ok = user, true
		}
	}
	return found, ok
}

// wantsPage distinguishes a browser from a client application.
func wantsPage(r *http.Request) bool {
	return strings.HasPrefix(r.UserAgent(), "Mozilla/") && strings.Contains(r.Header.Get("Accept"), "text/html")
}

// appLink omits the XHTTP settings for the Go default agent, which is what
// earlier xp2p releases send and whose parser rejects them.
func appLink(r *http.Request, user controlplane.SubscriptionUser) string {
	if strings.HasPrefix(r.UserAgent(), "Go-http-client/") {
		return user.PlainLink
	}
	if user.AppLink != "" {
		return user.AppLink
	}
	return user.Link
}

func language(accept string) string {
	first, _, _ := strings.Cut(accept, ",")
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(first)), "ru") {
		return "ru"
	}
	return "en"
}
