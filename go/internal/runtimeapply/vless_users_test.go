package runtimeapply

import "testing"

func TestVLESSClientChangeDoesNotReplaceInbound(t *testing.T) {
	doc := func(clients, rules string) []byte {
		return []byte(`{"inbounds":[{"tag":"in","protocol":"vless","port":1,"settings":{"clients":[` + clients +
			`],"decryption":"none"}}],"outbounds":[{"tag":"direct"}],"routing":{"rules":[` + rules + `]}}`)
	}
	portal := `{"email":"portal","id":"a","reverse":{"tag":"portal.rev"}}`
	added := portal + `,{"email":"new","id":"b"}`
	rule := `{"ruleTag":"r","outboundTag":"direct","ip":["192.0.2.0/24"]}`
	for name, pair := range map[string][2][]byte{
		"user added":          {doc(portal, ""), doc(added, "")},
		"user removed":        {doc(added, ""), doc(portal, "")},
		"user and rule added": {doc(portal, ""), doc(added, rule)},
	} {
		diff, err := ClassifyXrayConfigDiff(pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(diff.AddedInbounds)+len(diff.RemovedInbounds) != 0 {
			t.Fatalf("%s replaced the inbound: %s", name, diff.Kind)
		}
		if len(diff.AddedInboundUsers)+len(diff.RemovedInboundUsers) != 1 {
			t.Fatalf("%s: user changes = %d/%d", name, len(diff.AddedInboundUsers), len(diff.RemovedInboundUsers))
		}
	}
}

func TestSharedReverseTagNeedsRestart(t *testing.T) {
	doc := func(clients string) []byte {
		return []byte(`{"inbounds":[{"tag":"in","protocol":"vless","settings":{"clients":[` + clients + `]}}]}`)
	}
	old := `{"email":"old","id":"a","reverse":{"tag":"portal.rev"}}`
	both := old + `,{"email":"new","id":"b","reverse":{"tag":"portal.rev"}}`
	current := `{"email":"new","id":"b","reverse":{"tag":"portal.rev"}}`
	for name, pair := range map[string][2][]byte{
		"rotation starts": {doc(old), doc(both)},
		"rotation ends":   {doc(both), doc(current)},
	} {
		diff, err := ClassifyXrayConfigDiff(pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if diff.Kind != DiffUnsupported {
			t.Fatalf("%s: kind = %s, want unsupported", name, diff.Kind)
		}
	}
}
