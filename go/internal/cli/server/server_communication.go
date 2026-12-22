package servercmd

import (
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/server"
	"github.com/spf13/cobra"
)

// saveInstallCommunication draws random values for new installations only.
func planInstallCommunication(cfg config.ServerConfig, tunnelPort, port, path string, installed bool) (server.CommunicationRequest, error) {
	cfg.TrojanPort = tunnelPort
	return server.PlanCommunication(cfg, server.CommunicationRequest{Port: port, Path: path}, installed)
}

func saveInstallCommunication(cfg config.ServerConfig, tunnelPort string, req server.CommunicationRequest, installed bool) error {
	cfg.TrojanPort = tunnelPort
	save := server.InitCommunication
	if installed {
		save = server.ChangeCommunication
	}
	value, err := save(cfg, req)
	if err != nil {
		return err
	}
	logCommunication(value)
	return nil
}

func logCommunication(value server.Communication) {
	logging.Info("server communication settings", "port", value.Port, "path", value.Path)
}

func addCommunicationFlags(cmd *cobra.Command, port, path *string) {
	cmd.Flags().StringVarP(port, "communication-port", "Q", "", "communication port for heartbeat and control (random for new installations)")
	cmd.Flags().StringVarP(path, "communication-path", "Y", "", "communication URL path, / for none (random for new installations)")
}

func newServerCommunicationCmd(cfg commandConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "communication",
		Short: "Manage the communication port and path",
	}
	var port, path string
	set := &cobra.Command{
		Use:   "set",
		Short: "Change the communication port and path (random when omitted)",
		RunE: func(_ *cobra.Command, _ []string) error {
			return errorForCode(runServerCommunicationSet(cfg().Server, port, path))
		},
	}
	addCommunicationFlags(set, &port, &path)
	retire := &cobra.Command{
		Use:   "retire",
		Short: "Stop serving the previous communication port and path",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := server.RetirePreviousCommunication(cfg().Server); err != nil {
				logging.Error("server communication retire failed", "err", err)
				return errorForCode(1)
			}
			logging.Info("server communication retire completed")
			return nil
		},
	}
	cmd.AddCommand(set, retire)
	return cmd
}

func runServerCommunicationSet(cfg config.ServerConfig, port, path string) int {
	if port == "" && path == "" {
		generated, err := server.RandomCommunication(cfg)
		if err != nil {
			logging.Error("server communication set failed", "err", err)
			return 1
		}
		port, path = generated.Port, generated.Path
	}
	if _, err := server.ChangeCommunication(cfg, server.CommunicationRequest{Port: port, Path: path}); err != nil {
		logging.Error("server communication set failed", "err", err)
		return 1
	}
	logging.Info("server communication set completed")
	return 0
}
