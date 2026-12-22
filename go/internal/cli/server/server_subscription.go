package servercmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	clioutput "github.com/NlightN22/xray-p2p/go/internal/cli/output"
	"github.com/NlightN22/xray-p2p/go/internal/config"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
	"github.com/NlightN22/xray-p2p/go/internal/server"
)

func addSubscriptionPortFlag(cmd *cobra.Command, port *string) {
	cmd.Flags().StringVarP(port, "subscription-port", "z", "", "port of user subscription URLs (random for new installations)")
}

func newServerSubscriptionCmd(cfg commandConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "subscription",
		Short: "Manage user subscription URLs",
	}
	var port string
	enable := &cobra.Command{
		Use:   "enable",
		Short: "Serve subscription URLs (random free port when omitted)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			value, err := server.EnableSubscription(commandContext(cmd), cfg().Server, port)
			if err != nil {
				return subscriptionFailure("enable", err)
			}
			logging.Info("server subscription enable completed", "port", value)
			return nil
		},
	}
	addSubscriptionPortFlag(enable, &port)
	disable := &cobra.Command{
		Use:   "disable",
		Short: "Stop serving subscription URLs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := server.DisableSubscription(commandContext(cmd)); err != nil {
				return subscriptionFailure("disable", err)
			}
			logging.Info("server subscription disable completed")
			return nil
		},
	}
	show := newSubscriptionURLCmd("show <user>", "Print a user's subscription URL", func(_ context.Context, user string) (server.SubscriptionURL, error) {
		return server.ShowSubscription(cfg(), user)
	})
	rotate := newSubscriptionURLCmd("rotate <user>", "Issue a new subscription URL and revoke the previous one", func(ctx context.Context, user string) (server.SubscriptionURL, error) {
		return server.RotateSubscription(ctx, cfg(), user)
	})
	revoke := &cobra.Command{
		Use:   "revoke <user>",
		Short: "Remove a user's subscription URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := server.RevokeSubscription(commandContext(cmd), args[0]); err != nil {
				return subscriptionFailure("revoke", err)
			}
			logging.Info("server subscription revoke completed", "user", args[0])
			return nil
		},
	}
	cmd.AddCommand(enable, disable, show, rotate, revoke)
	return cmd
}

// newSubscriptionURLCmd prints the URL to standard output: it is a secret and
// must not reach the logs.
func newSubscriptionURLCmd(use, short string, run func(context.Context, string) (server.SubscriptionURL, error)) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := run(commandContext(cmd), args[0])
			if err != nil {
				return subscriptionFailure(cmd.Name(), err)
			}
			if result.SelfSigned {
				logging.Warn("the certificate is self-signed: client applications will reject the subscription URL and browsers will warn")
			}
			if clioutput.Enabled(cmd) {
				return clioutput.SetResult(cmd, result)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), result.URL)
			return err
		},
	}
}

func subscriptionFailure(action string, err error) error {
	logging.Error("server subscription "+action+" failed", "err", err)
	return errorForCode(1)
}

func saveInstallSubscription(cfg config.ServerConfig, port int) error {
	if err := server.InitSubscriptionPort(cfg, port); err != nil {
		return err
	}
	if port != 0 {
		logging.Info("server subscription settings", "port", port)
	}
	return nil
}
