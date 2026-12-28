package server

import (
	"encoding/json"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/runtimeapply"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

// The user list and the zone's outbound are routing rules, which apply to the
// running server; zones and resolvers live in the dns section, which has no API.
func TestSplitDNSChangesApplyModes(t *testing.T) {
	build := func(users []string, via, domain string) []byte {
		doc := splitDNSDoc()
		err := applySplitDNS(doc, config.ServerDNSConfig{
			Servers: []string{"1.1.1.1"}, Users: users,
			Zones: []config.ServerDNSZone{{Domains: []string{domain}, Server: "10.0.0.53", Via: via}},
		}, testScope("a.rev", "b.rev"))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	base := build([]string{"anna"}, "a.rev", "corp.test")
	for name, tc := range map[string]struct {
		candidate []byte
		runtime   bool
	}{
		"users":  {build([]string{"anna", "bob"}, "a.rev", "corp.test"), true},
		"via":    {build([]string{"anna"}, "b.rev", "corp.test"), true},
		"domain": {build([]string{"anna"}, "a.rev", "other.test"), false},
	} {
		diff, err := runtimeapply.ClassifyXrayConfigDiff(base, tc.candidate)
		if err != nil {
			t.Fatal(err)
		}
		if got := diff.Kind == runtimeapply.DiffRoutingOnly; got != tc.runtime {
			t.Errorf("%s: kind = %s (%s)", name, diff.Kind, diff.Reason)
		}
		if tc.runtime {
			if err := xrayapi.ValidateRoutingRules(diff.CandidateRules); err != nil {
				t.Errorf("%s: rules cannot be sent through the API: %v", name, err)
			}
		}
	}
}
