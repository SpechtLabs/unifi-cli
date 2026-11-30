package clients

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/query"
)

// action describes one verb that acts on a client.
type action struct {
	verb    string
	short   string
	action  api.ClientAction
	confirm string
	done    string
}

// The client actions.
var (
	blockAction = action{
		verb: "block", short: "Block a client from the network", action: api.ClientActionBlock,
		confirm: "Block %s from the network?", done: "Blocked %s.",
	}
	unblockAction = action{
		verb: "unblock", short: "Let a blocked client back on the network", action: api.ClientActionUnblock,
		done: "Unblocked %s.",
	}
	reconnectAction = action{
		verb: "reconnect", short: "Disconnect a client so that it reconnects", action: api.ClientActionReconnect,
		done: "Asked %s to reconnect.",
	}
	forgetAction = action{
		verb: "forget", short: "Forget a client and its history", action: api.ClientActionForget,
		confirm: "Forget %s and its history?", done: "Forgot %s.",
	}
)

// newActionCommand returns the command of one client action.
func newActionCommand(opts *options, verb action) *cobra.Command {
	cmd := &cobra.Command{
		Use:               verb.verb + " <client>",
		Short:             verb.short,
		Example:           fmt.Sprintf("  unifi clients %s \"Living Room TV\"", verb.verb),
		Args:              support.ExactArgs("client"),
		ValidArgsFunction: completion.FirstArg(completion.Clients(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAction(cmd, opts, verb, args[0])
		},
	}

	if verb.confirm != "" {
		support.AddYesFlag(cmd)
	}

	return cmd
}

// runAction performs a client action after confirmation.
func runAction(cmd *cobra.Command, opts *options, verb action, reference string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	clients, clientsErr := session.Client.Clients(scope.Context(), session.Site)
	if clientsErr != nil {
		return clientsErr
	}

	client, findErr := query.FindClient(clients, reference)
	if findErr != nil {
		return findErr
	}

	if verb.confirm != "" {
		if confirmErr := scope.Confirm(fmt.Sprintf(verb.confirm, client.Name)); confirmErr != nil {
			return confirmErr
		}
	}

	if actionErr := session.Client.ClientAction(scope.Context(), session.Site, client, verb.action); actionErr != nil {
		return humane.Wrap(actionErr, fmt.Sprintf("The client %q could not be changed.", client.Name),
			"Check that your API key may change the network; read-only keys cannot.")
	}

	return scope.Done(verb.done, client.Name)
}
