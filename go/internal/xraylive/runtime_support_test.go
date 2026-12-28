package xraylive

import (
	"context"
	"testing"

	"github.com/NlightN22/xray-p2p/go/internal/apply"
)

func TestInexpressibleResourcesNeedRestart(t *testing.T) {
	opts := testOptions(t, t.TempDir(), apply.RoleServer)
	direct := `{"tag":"direct","protocol":"freedom","settings":{}}`
	chain := `{"tag":"chain","protocol":"socks","settings":{"servers":[{"address":"127.0.0.1","port":51180}]}}`
	socks := `{"tag":"local","protocol":"socks","listen":"127.0.0.1","port":51181,"settings":{"auth":"password"}}`
	rule := `{"type":"field","ruleTag":"balanced","balancerTag":"pool"}`
	doc := func(inbounds, outbounds, rules string) []byte {
		return []byte(`{"api":{"listen":"127.0.0.1:10085"},"inbounds":[` + inbounds + `],"outbounds":[` + outbounds + `],"routing":{"rules":[` + rules + `]}}`)
	}
	without := doc("", direct, "")
	for name, pair := range map[string][2][]byte{
		"outbound added":   {without, doc("", direct+","+chain, "")},
		"outbound removed": {doc("", direct+","+chain, ""), without},
		"inbound added":    {without, doc(socks, direct, "")},
		"rule appended":    {without, doc("", direct, rule)},
	} {
		writeLive(t, opts.LiveDir, pair[0], []byte(`{"version":1}`))
		req, err := apply.NewRequest(apply.RoleServer)
		if err != nil {
			t.Fatal(err)
		}
		if err := apply.WriteRequest(opts.RequestPath, req, ""); err != nil {
			t.Fatal(err)
		}
		opts.Compile = func(string, string) (Artifacts, error) {
			return Artifacts{XrayJSON: pair[1], MetaJSON: []byte(`{"version":1}`)}, nil
		}
		result, err := TryApplyRoutingPending(context.Background(), opts)
		if err != nil || result != RuntimeApplyUnsupported {
			t.Fatalf("%s: result = %s, err = %v", name, result, err)
		}
	}
}
