package clients

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// action describes one verb that acts on clients.
type action struct {
	verb    string
	short   string
	long    string
	example string
	action  api.ClientAction

	// several reports whether the verb takes more than one client.
	several bool

	// check looks at a client's state before anything is done. It returns
	// an error when the action is impossible, or a message when there is
	// nothing to do because the client already is where the action leads.
	check func(client api.Client) (unchanged string, impossible humane.Error)

	// disrupts reports whether the action takes a client offline that is
	// connected right now, or destroys something; only then it asks first.
	disrupts func(client api.Client) bool

	// question asks for confirmation; it takes the names of the clients.
	question string

	// done and failed word the outcome; both take the name of the client.
	done   string
	failed string

	// offers picks the clients shell completion offers for the verb.
	offers func(client api.Client) bool
}

// The client actions.
var (
	blockAction = action{
		verb: "block", short: "Block clients from the network", action: api.ClientActionBlock, several: true,
		long: "Block clients from the network until they are unblocked. Blocking a\n" +
			"client that is connected cuts it off at once, so it asks for\n" +
			"confirmation; a client that is already blocked is left as it is.",
		example: "  unifi clients block \"Unknown ESP Device\"\n  unifi clients block \"Guest-iPhone\" \"DESKTOP-7Q2K4LM\" --yes",
		check: func(client api.Client) (string, humane.Error) {
			if client.Blocked {
				return fmt.Sprintf("%s is already blocked.", client.Name), nil
			}

			return "", nil
		},
		disrupts: isConnected,
		question: "Block %s from the network?", done: "Blocked %s.", failed: "The client %q could not be blocked.",
		offers: func(client api.Client) bool { return !client.Blocked },
	}
	unblockAction = action{
		verb: "unblock", short: "Let blocked clients back on the network", action: api.ClientActionUnblock, several: true,
		long:    "Lift the block of clients. A client that is not blocked is left as it is.",
		example: "  unifi clients get --blocked\n  unifi clients unblock \"Unknown ESP Device\"",
		check: func(client api.Client) (string, humane.Error) {
			if !client.Blocked {
				return fmt.Sprintf("%s is not blocked.", client.Name), nil
			}

			return "", nil
		},
		done: "Unblocked %s.", failed: "The client %q could not be unblocked.",
		offers: func(client api.Client) bool { return client.Blocked },
	}
	reconnectAction = action{
		verb: "reconnect", short: "Disconnect clients so that they reconnect", action: api.ClientActionReconnect, several: true,
		long: "Disconnect clients for a moment. They reconnect on their own, which\n" +
			"makes a wireless client pick the best access point again. Only a client\n" +
			"that is connected can be asked to.",
		example: "  unifi clients reconnect \"iPad Air\"\n  unifi clients reconnect \"iPad Air\" \"Pixel 9 Pro\"",
		check: func(client api.Client) (string, humane.Error) {
			switch {
			case client.Blocked:
				return "", humane.New(fmt.Sprintf("The client %q is blocked, so it cannot reconnect.", client.Name),
					fmt.Sprintf("Unblock it first with `unifi clients unblock %q`.", client.Name))
			case !client.Online:
				return "", humane.New(fmt.Sprintf("The client %q is not connected, so there is nothing to reconnect.", client.Name),
					"List the connected clients with `unifi clients get`.")
			}

			return "", nil
		},
		done: "Asked %s to reconnect.", failed: "The client %q could not be reconnected.",
		offers: isConnected,
	}
	forgetAction = action{
		verb: "forget", short: "Forget a client and its history", action: api.ClientActionForget,
		long: "Remove a client and everything the controller remembers about it: its\n" +
			"name, its fixed address and its statistics. This cannot be undone, so\n" +
			"the command always asks for confirmation.",
		example:  "  unifi clients forget \"Old Laptop\"\n  unifi clients forget \"Old Laptop\" --yes",
		disrupts: func(api.Client) bool { return true },
		question: "Forget %s and its history?", done: "Forgot %s.", failed: "The client %q could not be forgotten.",
	}
)

// isConnected reports whether a client is on the network right now.
func isConnected(client api.Client) bool {
	return client.Online && !client.Blocked
}

// newActionCommand returns the command of one client action.
func newActionCommand(opts *options, verb action) *cobra.Command {
	offered := completion.Clients(opts.application)
	if verb.offers != nil {
		offered = completion.ClientsWhere(opts.application, verb.verb, verb.offers)
	}

	cmd := &cobra.Command{
		Use:               verb.verb + " <client>",
		Short:             verb.short,
		Long:              verb.long,
		Example:           verb.example,
		Args:              support.ExactArgs("client"),
		ValidArgsFunction: completion.FirstArg(offered),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAction(cmd, opts, verb, args)
		},
	}

	if verb.several {
		cmd.Use = verb.verb + " <client>..."
		cmd.ValidArgsFunction = completion.Each(offered)
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return nil
			}

			return humane.New(fmt.Sprintf("`%s` needs at least one client.", cmd.CommandPath()),
				fmt.Sprintf("Name the clients, as in `%s \"iPad Air\" \"Pixel 9 Pro\"`.", cmd.CommandPath()),
				"List them with `unifi clients get`.")
		}
	}

	support.AddYesFlag(cmd)

	return cmd
}

// planned is one client an action is about to act on, with what the check
// of its state found.
type planned struct {
	client    api.Client
	unchanged string

	// impossible says why the action cannot be carried out on this target.
	impossible humane.Error
}

// runAction performs a client action on the named clients: it checks every
// client first, asks once when a connected client is about to be cut off,
// and then acts on each, going on past a client that fails.
func runAction(cmd *cobra.Command, opts *options, verb action, references []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Looking up the client").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	clients, clientsErr := session.Client.Clients(scope.Context(), session.Site)
	if clientsErr != nil {
		return clientsErr
	}

	plan, planErr := verb.plan(clients, references)
	if planErr != nil {
		return planErr
	}

	// One target that cannot be acted on is a failed command, with its
	// advice; among several it is one line of the report.
	if len(plan) == 1 && plan[0].impossible != nil {
		return plan[0].impossible
	}

	if confirmErr := verb.confirm(scope, plan); confirmErr != nil {
		return confirmErr
	}

	results := make([]support.ActionResult, 0, len(plan))

	for _, item := range plan {
		result, actionErr := verb.perform(scope, session, item)

		// One target that failed is a failed command, reported like any
		// other error, with its cause; among several, a failure is one
		// line of the report.
		if actionErr != nil && len(plan) == 1 {
			return actionErr
		}

		results = append(results, result)
	}

	if !verb.several {
		return scope.Acted(results[0])
	}

	if emitErr := scope.ActedOnAll(results); emitErr != nil {
		return emitErr
	}

	if support.AnyFailed(results) {
		return support.ExitCodeError{Code: support.ExitError}
	}

	return nil
}

// plan resolves the references and checks the state of every client. A name
// that matches nothing, or several things, makes the whole request
// meaningless and fails it before anything is done. A client that is named
// well but cannot be acted on is a result of its own: the others are still
// acted on.
func (verb action) plan(clients []api.Client, references []string) ([]planned, humane.Error) {
	plan := make([]planned, 0, len(references))
	seen := map[string]bool{}

	for _, reference := range references {
		client, findErr := query.FindClient(clients, reference)
		if findErr != nil {
			return nil, findErr
		}

		key := client.ID + "|" + client.MAC
		if seen[key] {
			continue
		}

		seen[key] = true
		item := planned{client: client}

		if verb.check != nil {
			item.unchanged, item.impossible = verb.check(client)
		}

		plan = append(plan, item)
	}

	return plan, nil
}

// confirm asks once for all clients the action cuts off or destroys.
func (verb action) confirm(scope *support.Scope, plan []planned) humane.Error {
	names := []string{}

	for _, item := range plan {
		if item.unchanged == "" && item.impossible == nil && verb.disrupts != nil && verb.disrupts(item.client) {
			names = append(names, item.client.Name)
		}
	}

	if len(names) == 0 {
		return nil
	}

	return scope.Confirm(fmt.Sprintf(verb.question, format.List(names)))
}

// perform acts on one client and reports the outcome: as a result for the
// report of several clients, and, when it failed, as the error with its
// cause and advice.
func (verb action) perform(scope *support.Scope, session app.Session, item planned) (support.ActionResult, humane.Error) {
	client := item.client
	target := support.ActionTarget{Kind: support.TargetClient, Name: client.Name, ID: client.ID, MAC: client.MAC}

	if item.impossible != nil {
		return support.Failed(verb.verb, target, item.impossible.Error()), item.impossible
	}

	if item.unchanged != "" {
		return support.Unchanged(verb.verb, target, item.unchanged), nil
	}

	if actionErr := session.Client.ClientAction(scope.Context(), session.Site, client, verb.action); actionErr != nil {
		scope.App.Logger().Error("client action failed", "action", verb.verb, "client", client.Name, "error", actionErr.Error())

		message := fmt.Sprintf(verb.failed, client.Name)

		return support.FailedBecause(verb.verb, target, message, actionErr), humane.Wrap(actionErr, message, support.WriteAdvice(actionErr)...)
	}

	return support.Changed(verb.verb, target, fmt.Sprintf(verb.done, client.Name)), nil
}
