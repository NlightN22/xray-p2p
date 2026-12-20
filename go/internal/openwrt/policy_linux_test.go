//go:build linux

package openwrt

import "testing"

func TestHasRule(t *testing.T) {
	out := "0:\tfrom all lookup local\n99:\tfrom all to 10.11.11.1 lookup main\n100:\tfrom all to 10.20.0.0/24 lookup 200\n"
	for _, tc := range []struct {
		cidr, table, priority string
		want                  bool
	}{
		{"10.11.11.1/32", "main", "99", true},
		{"10.20.0.0/24", "200", "100", true},
		{"10.11.11.1/32", "main", "100", false},
		{"10.11.11.2/32", "main", "99", false},
	} {
		if got := hasRule(out, tc.cidr, tc.table, tc.priority); got != tc.want {
			t.Errorf("hasRule(%s, %s, %s) = %v", tc.cidr, tc.table, tc.priority, got)
		}
	}
}
