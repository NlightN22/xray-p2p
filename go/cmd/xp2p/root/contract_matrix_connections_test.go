package root

import (
	"context"
	"errors"
	"strings"
	"testing"

	clientcmd "github.com/NlightN22/xray-p2p/go/internal/cli/client"
	"github.com/NlightN22/xray-p2p/go/internal/client"
)

func clientConnectionsContractCase() contractCase {
	command := []string{"client", "connections"}
	return contractCase{
		coverage: contractCovered,
		success:  command,
		empty:    command,
		failure:  command,
		setup: func(t *testing.T, mode string) {
			t.Cleanup(clientcmd.SetConnectionsForTesting(func(context.Context) ([]client.EndpointConnections, error) {
				switch mode {
				case "error":
					return nil, errors.New("socket table unavailable")
				case "empty":
					return nil, nil
				}
				return []client.EndpointConnections{{
					Tag: "primary", Address: "edge.example", Port: 443,
					Transport: "xhttp", MaxConnections: 1, Established: 2,
				}}, nil
			}))
		},
		assertResult: func(t *testing.T, result map[string]any) {
			endpoints, ok := result["endpoints"].([]any)
			if !ok || len(endpoints) != 1 {
				t.Fatalf("endpoints=%#v", result["endpoints"])
			}
			endpoint, ok := endpoints[0].(map[string]any)
			if !ok || endpoint["max_connections"] != float64(1) || endpoint["established_tcp"] != float64(2) {
				t.Fatalf("endpoint JSON types changed: %#v", endpoints[0])
			}
		},
		assertEmpty: func(t *testing.T, result map[string]any) {
			endpoints, ok := result["endpoints"].([]any)
			if !ok || endpoints == nil || len(endpoints) != 0 {
				t.Fatalf("empty endpoints must be []: %#v", result["endpoints"])
			}
		},
		emptyResult:      "endpoints is a non-nil empty array without enabled endpoints",
		credentialPolicy: "no credential is read into the result",
		edgeCases:        []string{"number", "ANSI-free streams"},
		platform:         "windows,linux",
		human:            command,
		assertHuman: func(t *testing.T, output, _ string) {
			for _, expected := range []string{"MAX_CONNECTIONS", "ESTABLISHED_TCP", "edge.example:443", "xhttp"} {
				if !strings.Contains(output, expected) {
					t.Fatalf("human output is missing %q: %q", expected, output)
				}
			}
		},
	}
}
