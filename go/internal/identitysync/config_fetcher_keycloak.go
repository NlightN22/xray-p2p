//go:build windows || linux

package identitysync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	ownedhttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

const defaultKeycloakPageSize = 100

type keycloakUser struct {
	ID            string `json:"id"`
	Username      string `json:"username"`
	FirstName     string `json:"firstName"`
	LastName      string `json:"lastName"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
	Enabled       bool   `json:"enabled"`
}

type keycloakGroup struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	SubGroupCount int             `json:"subGroupCount"`
	SubGroups     []keycloakGroup `json:"subGroups"`
}

// fetchSCIM reads users and groups from the Keycloak Admin API.
func (f ConfigFetcher) fetchSCIM(ctx context.Context, provider ProviderRef) (snapshot Snapshot, returnErr error) {
	session, err := f.keycloakSession()
	if err != nil {
		return Snapshot{}, err
	}
	defer func() { returnErr = errors.Join(returnErr, session.close()) }()

	users, err := keycloakList(ctx, session, "/users", func(u keycloakUser) string { return u.ID })
	if err != nil {
		return Snapshot{}, fmt.Errorf("list users: %w", err)
	}
	snapshot = Snapshot{Provider: provider, Complete: true}
	known := map[string]bool{}
	for _, user := range users {
		known[user.ID] = true
		snapshot.Subjects = append(snapshot.Subjects, SnapshotSubject{
			ExternalSubject: user.ID,
			DisplayName:     strings.TrimSpace(user.FirstName + " " + user.LastName),
			Email:           strings.TrimSpace(user.Email),
			InactiveReason:  keycloakInactiveReason(user),
		})
	}

	groups, err := keycloakList(ctx, session, "/groups", func(g keycloakGroup) string { return g.ID })
	if err != nil {
		return Snapshot{}, fmt.Errorf("list groups: %w", err)
	}
	for _, group := range groups {
		if err := appendKeycloakGroup(ctx, session, &snapshot, known, group, ""); err != nil {
			return Snapshot{}, err
		}
	}
	return snapshot, nil
}

func keycloakInactiveReason(user keycloakUser) string {
	switch {
	case !user.Enabled:
		return InactiveDisabled
	case !user.EmailVerified || strings.TrimSpace(user.Email) == "":
		return InactiveEmailUnverified
	default:
		return ""
	}
}

// appendKeycloakGroup adds a group and its subgroups; a subgroup ID is its path, such as "staff/admins".
func appendKeycloakGroup(ctx context.Context, session *keycloakSession, snapshot *Snapshot, known map[string]bool, group keycloakGroup, parent string) error {
	name := parent + group.Name
	base := "/groups/" + url.PathEscape(group.ID)
	members, err := keycloakList(ctx, session, base+"/members", func(u keycloakUser) string { return u.ID })
	if err != nil {
		return fmt.Errorf("list members of group %q: %w", name, err)
	}
	children := group.SubGroups
	if group.SubGroupCount > len(children) {
		children, err = keycloakList(ctx, session, base+"/children", func(g keycloakGroup) string { return g.ID })
		if err != nil {
			return fmt.Errorf("list subgroups of group %q: %w", name, err)
		}
	}
	item := SnapshotGroup{ID: name, DisplayName: name}
	for _, member := range members {
		// Service accounts can be members but are not listed as users.
		if known[member.ID] {
			item.MemberSubjects = append(item.MemberSubjects, member.ID)
		}
	}
	for _, child := range children {
		item.MemberGroups = append(item.MemberGroups, name+"/"+child.Name)
	}
	snapshot.Groups = append(snapshot.Groups, item)
	for _, child := range children {
		if err := appendKeycloakGroup(ctx, session, snapshot, known, child, name+"/"); err != nil {
			return err
		}
	}
	return nil
}

// keycloakList reads every page. Pages overlap so that entries deleted during
// the listing do not shift others past the reader.
func keycloakList[T any](ctx context.Context, session *keycloakSession, path string, id func(T) string) ([]T, error) {
	size := session.pageSize
	overlap := size / 10
	seen := map[string]bool{}
	var all []T
	for first := 0; ; first += size - overlap {
		query := url.Values{"first": {strconv.Itoa(first)}, "max": {strconv.Itoa(size)}, "briefRepresentation": {"true"}}
		var page []T
		if err := session.get(ctx, path+"?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		added := 0
		for _, item := range page {
			if key := id(item); key != "" && !seen[key] {
				seen[key] = true
				all = append(all, item)
				added++
			}
		}
		// A filtered page can be short, so only a page with nothing new ends the list.
		if added == 0 {
			if len(page) < size {
				return all, nil
			}
			return nil, errors.New("provider repeats the same page")
		}
	}
}

func (f ConfigFetcher) keycloakSession() (*keycloakSession, error) {
	cfg := f.Config.SCIM
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	clientID := strings.TrimSpace(cfg.ClientID)
	if endpoint == "" || clientID == "" || strings.TrimSpace(f.Config.Secret) == "" {
		return nil, errors.New("scim endpoint, client_id and secret are required")
	}
	tokenURL := strings.TrimSpace(cfg.TokenURL)
	if tokenURL == "" {
		base, realm, ok := strings.Cut(endpoint, "/admin/realms/")
		if !ok {
			return nil, errors.New("scim token_url is required when endpoint has no /admin/realms/ path")
		}
		tokenURL = base + "/realms/" + realm + "/protocol/openid-connect/token"
	}
	timeout := 10 * time.Second
	if parsed, err := time.ParseDuration(strings.TrimSpace(cfg.Timeout)); err == nil && parsed > 0 {
		timeout = parsed
	}
	pageSize := cfg.PageSize
	if pageSize <= 0 {
		pageSize = defaultKeycloakPageSize
	}
	return &keycloakSession{
		OwnedClient: newKeycloakClient(ownedhttp.ClientOptions{Timeout: timeout}, cfg.InsecureTLS),
		endpoint:    endpoint,
		tokenURL:    tokenURL,
		clientID:    clientID,
		secret:      f.Config.Secret,
		pageSize:    pageSize,
	}, nil
}
