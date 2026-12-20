package clientcmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/NlightN22/xray-p2p/go/internal/client"
	clioutput "github.com/NlightN22/xray-p2p/go/internal/cli/output"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

var clientConnectionsFunc = client.ListConnections

type clientConnectionResult struct {
	Tag            string `json:"tag"`
	Address        string `json:"address"`
	Port           int    `json:"port"`
	Transport      string `json:"transport"`
	MaxConnections int    `json:"max_connections"`
	Established    int    `json:"established_tcp"`
}

type clientConnectionsResult struct {
	Endpoints []clientConnectionResult `json:"endpoints"`
}

func newClientConnectionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "connections",
		Short: "Show XMUX pool limits and established TCP connections per endpoint",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return errorForCode(runClientConnections(commandContext(cmd)))
		},
	}
}

func runClientConnections(ctx context.Context) int {
	records, err := clientConnectionsFunc(ctx)
	if err != nil {
		logging.Error("xp2p client connections failed", "err", err)
		return 1
	}
	if clioutput.EnabledContext(ctx) {
		result := clientConnectionsResult{Endpoints: make([]clientConnectionResult, 0, len(records))}
		for _, record := range records {
			result.Endpoints = append(result.Endpoints, clientConnectionResult(record))
		}
		if err := clioutput.SetResultContext(ctx, result); err != nil {
			logging.Error("xp2p client connections: publish JSON result failed", "err", err)
			return 1
		}
		return 0
	}
	fmt.Println("TAG\tTARGET\tTRANSPORT\tMAX_CONNECTIONS\tESTABLISHED_TCP")
	for _, r := range records {
		limit := "-"
		if r.MaxConnections > 0 {
			limit = fmt.Sprint(r.MaxConnections)
		}
		fmt.Printf("%s\t%s:%d\t%s\t%s\t%d\n", r.Tag, r.Address, r.Port, r.Transport, limit, r.Established)
	}
	return 0
}
