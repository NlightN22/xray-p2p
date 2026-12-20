package netstate

import (
	"strings"
	"testing"
)

func TestParseProcTCPCountsEstablishedPeers(t *testing.T) {
	peers := map[string]int{}
	table := `  sl  local_address rem_address   st
   0: 0100007F:C000 0B0A3E0A:E2E3 01
   1: 0100007F:C001 0B0A3E0A:E2E3 01
   2: 0100007F:C002 0B0A3E0A:E2E3 06`
	if err := parseProcTCP(strings.NewReader(table), peers); err != nil {
		t.Fatal(err)
	}
	if peers["10.62.10.11:58083"] != 2 || len(peers) != 1 {
		t.Fatalf("unexpected peers %v", peers)
	}
}

func TestParseNetstatCountsEstablishedPeers(t *testing.T) {
	peers := map[string]int{}
	table := "  TCP    10.0.0.2:5000    10.0.0.1:443    ESTABLISHED\n  TCP    10.0.0.2:5001    10.0.0.1:443    TIME_WAIT\n"
	if err := parseNetstat(strings.NewReader(table), peers); err != nil {
		t.Fatal(err)
	}
	if peers["10.0.0.1:443"] != 1 {
		t.Fatalf("unexpected peers %v", peers)
	}
}
