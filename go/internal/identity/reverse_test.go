package identity

import "testing"

func TestReverseCredentialScope(t *testing.T) {
	a, err := ReverseCredential("existing-secret", "channel-a")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := ReverseCredential("existing-secret", "channel-a")
	canonical, _ := ReverseCredential("existing-secret", "CHANNEL-A.")
	otherChannel, _ := ReverseCredential("existing-secret", "channel-b")
	rotated, _ := ReverseCredential("rotated-secret", "channel-a")
	if a != again || a != canonical || a == otherChannel || a == rotated || len(a) != 36 {
		t.Fatal("reverse credential is not stable and isolated by channel and credential")
	}
	if _, err := ReverseCredential("", "channel"); err == nil {
		t.Fatal("accepted missing authentication secret")
	}
}
