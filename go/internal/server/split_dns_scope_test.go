package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
)

func testScope(reverseTags ...string) splitDNSScope {
	return splitDNSScope{inboundTag: "in", directTag: "direct", reverseTags: reverseTags, users: []trojanClient{{Email: "anna"}, {Email: "bob"}}}
}

func TestSplitDNSKeepsSnippetPrecedenceAndFailsClosed(t *testing.T) {
	block := map[string]any{"type": "field", "ruleTag": "user-block", "outboundTag": "direct"}
	doc := splitDNSDoc()
	routing := doc["routing"].(map[string]any)
	routing["rules"] = append([]any{block}, routing["rules"].([]any)...)
	scope := testScope()
	scope.afterSystem = []any{block}
	err := applySplitDNS(doc, config.ServerDNSConfig{
		Servers: []string{"9.9.9.9"}, Users: []string{"ANNA"},
		Zones: []config.ServerDNSZone{{Domains: []string{"*.Corp.Test."}, Server: "10.0.0.53", Via: "removed.rev"}},
	}, scope)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(doc)
	for _, want := range []string{
		`"domain:corp.test"`, `"user":["anna","anna.previous"]`, `"outboundTag":"dns-blocked"`,
		`"rewriteAddress":"9.9.9.9"`, `"rewritePort":53`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %s in %s", want, data)
		}
	}
	if first := doc["routing"].(map[string]any)["rules"].([]any)[0].(map[string]any)["ruleTag"]; first != "user-block" {
		t.Errorf("first rule = %v, want the snippet", first)
	}
}
