package root

import (
	"path/filepath"
	"strings"
	"testing"

	"os"

	"github.com/NlightN22/xray-p2p/go/internal/layout"
)

func registerSubscriptionContractCases(registry map[string]contractCase) {
	for _, action := range []string{"enable", "disable"} {
		registry["xp2p server subscription "+action] = subscriptionMutationCase(action)
	}
	registry["xp2p server subscription revoke"] = subscriptionMutationCase("revoke", "anna")
	for _, action := range []string{"show", "rotate"} {
		registry["xp2p server subscription "+action] = subscriptionURLCase(action)
	}
}

// subscriptionSetup gives the error mode a configuration the command rejects.
func subscriptionSetup(t *testing.T, mode string) {
	stage5BaseSetup(t)
	content := `[server]
host = "edge.example"
subscription_port = "31944"

[[server.trojan_users]]
email = "anna"
password = "matrix-secret"

[[server.subscription_access]]
user = "anna"
token = "matrix-token"
`
	if mode == "error" {
		content = "[server]\ncommunication_path = \"/a b\"\n"
	}
	writeContractFixture(t, filepath.Join(os.Getenv("XP2P_CONFIG_ROOT"), layout.ServerConfigFileName), content)
}

func subscriptionMutationCase(action string, rest ...string) contractCase {
	args := append([]string{"server", "subscription", action}, rest...)
	return stage5MutationCase(args, args, "server subscription "+action, subscriptionSetup,
		"server subscription "+action+" completed")
}

func subscriptionURLCase(action string) contractCase {
	args := []string{"server", "subscription", action, "anna"}
	result := subscriptionMutationCase(action, "anna")
	result.assertResult = func(t *testing.T, value map[string]any) {
		url, _ := value["url"].(string)
		if value["user"] != "anna" || !strings.HasPrefix(url, "https://edge.example:31944/s/") {
			t.Fatalf("unexpected URL result for user %v", value["user"])
		}
	}
	result.assertEmpty = result.assertResult
	result.credentialPolicy = "the subscription URL is returned on standard output only"
	result.human = args
	result.assertHuman = func(t *testing.T, output, _ string) {
		if !strings.Contains(output, "https://edge.example:31944/s/") {
			t.Fatal("human output is missing the URL")
		}
	}
	return result
}
