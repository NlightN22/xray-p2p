package identity

import "testing"

func TestCommunicationValues(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		port, err := NewCommunicationPort(30000)
		if err != nil || port < 20000 || port > 49999 || port == 30000 {
			t.Fatalf("port %d, %v", port, err)
		}
		path, err := NewCommunicationPath()
		if err != nil || len(path) != 17 || path[0] != '/' || seen[path] {
			t.Fatalf("path %q, %v", path, err)
		}
		seen[path] = true
	}
}
