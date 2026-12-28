package server

import (
	"testing"
	"unicode/utf8"
)

func TestSubscriptionTitle(t *testing.T) {
	for _, tc := range []struct{ person, server, want string }{
		{"Anna Petrova", "Hub", "Anna Petrova · Hub"},
		{"Константин Константинопольский", "Офис", "Константин Констан · Офис"},
		{"Anna", "a-very-long-server-label-name", "a-very-long-server-label-"},
	} {
		got := subscriptionTitle(tc.person, tc.server)
		if got != tc.want || utf8.RuneCountInString(got) > subscriptionTitleLimit {
			t.Errorf("subscriptionTitle(%q, %q) = %q, want %q", tc.person, tc.server, got, tc.want)
		}
	}
	if got := personName(nil, "anna@example.test"); got != "anna" {
		t.Errorf("personName = %q", got)
	}
	if got := renameLink("vless://id@host:443?type=xhttp#old@xp2p.local", "Anna · Hub"); got != "vless://id@host:443?type=xhttp#Anna%20%C2%B7%20Hub" {
		t.Errorf("renameLink = %q", got)
	}
}
