package server

import (
	"net/url"
	"strings"

	"github.com/NlightN22/xray-p2p/go/internal/identitysync"
)

// Client applications cut profile titles longer than this.
const subscriptionTitleLimit = 25

const subscriptionTitleSeparator = " · "

// subscriptionTitle returns "Person · server", shortening the person first.
func subscriptionTitle(person, server string) string {
	name, label := []rune(person), []rune(server)
	separator := []rune(subscriptionTitleSeparator)
	if room := subscriptionTitleLimit - len(separator) - len(label); len(name) > room {
		if room < 1 {
			if len(label) > subscriptionTitleLimit {
				label = label[:subscriptionTitleLimit]
			}
			return strings.TrimSpace(string(label))
		}
		name = name[:room]
	}
	return strings.TrimSpace(string(name)) + subscriptionTitleSeparator + server
}

// directoryNames maps user labels to the names the identity cache knows.
func directoryNames(directory *identitysync.Generation) map[string]string {
	if directory == nil {
		return nil
	}
	names := make(map[string]string, len(directory.Subjects))
	for _, subject := range directory.Subjects {
		name := strings.TrimSpace(subject.DisplayName)
		if name == "" {
			name, _, _ = strings.Cut(strings.TrimSpace(subject.Email), "@")
		}
		if name != "" {
			names[strings.ToLower(subject.UserLabel)] = name
		}
	}
	return names
}

// personName falls back to the label without its domain.
func personName(names map[string]string, label string) string {
	if name := names[strings.ToLower(label)]; name != "" {
		return name
	}
	name, _, _ := strings.Cut(label, "@")
	return name
}

// renameLink replaces the node name that client applications show.
func renameLink(link, name string) string {
	base, _, _ := strings.Cut(link, "#")
	return base + "#" + url.PathEscape(name)
}
