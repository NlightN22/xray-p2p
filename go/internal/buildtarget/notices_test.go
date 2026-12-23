package buildtarget

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The OpenWrt feed must be self-contained, so it carries its own copy.
func TestFeedCarriesCurrentThirdPartyNotices(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	read := func(path string) []byte {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	notices := read("THIRD_PARTY_NOTICES")
	feed := read("openwrt/feed/packages/utils/xp2p/files/usr/share/doc/xp2p/THIRD_PARTY_NOTICES")
	if !bytes.Equal(notices, feed) {
		t.Fatal("the OpenWrt feed copy of THIRD_PARTY_NOTICES is stale")
	}
	for _, line := range strings.Split(string(read("go.mod")), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "github.com/skip2/go-qrcode" {
			if !bytes.Contains(notices, []byte(fields[0]+" "+fields[1])) {
				t.Fatalf("notices do not name %s %s", fields[0], fields[1])
			}
			return
		}
	}
	t.Fatal("go-qrcode is no longer required; update THIRD_PARTY_NOTICES")
}
