package config

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Resolved is a context with the account and controller it names.
type Resolved struct {
	// Context is the context itself.
	Context Context

	// Account is the account the context authenticates with.
	Account Account

	// Controller is the controller the context talks to.
	Controller Controller
}

// Resolve looks up a context by name with its account and controller. An
// empty name selects the current context.
func (file File) Resolve(name string) (Resolved, humane.Error) {
	if name == "" {
		name = file.CurrentContext
	}

	if name == "" {
		return Resolved{}, humane.New("No context is selected.",
			"Sign in with `unifi login` to create your first context.",
			"Select an existing context with `unifi ctx use <name>`.")
	}

	context, found := file.Context(name)
	if !found {
		return Resolved{}, humane.New(fmt.Sprintf("Context %q does not exist.", name),
			"List your contexts with `unifi ctx get`.",
			fmt.Sprintf("Known contexts: %s.", joinOrNone(file.ContextNames())))
	}

	account, accountFound := file.Account(context.Account)
	if !accountFound {
		return Resolved{}, humane.New(
			fmt.Sprintf("Context %q uses the account %q, which does not exist.", name, context.Account),
			"Sign in again with `unifi login` to recreate the account.",
			fmt.Sprintf("Point the context at another account with `unifi ctx set %s --account <name>`.", name))
	}

	controller, controllerFound := file.Controller(context.Controller)
	if !controllerFound {
		return Resolved{}, humane.New(
			fmt.Sprintf("Context %q uses the controller %q, which does not exist.", name, context.Controller),
			"Sign in again with `unifi login` to recreate the controller.",
			fmt.Sprintf("Point the context at another controller with `unifi ctx set %s --controller <name>`.", name))
	}

	return Resolved{Context: context, Account: account, Controller: controller}, nil
}

// Context finds a context by name.
func (file File) Context(name string) (Context, bool) {
	index := slices.IndexFunc(file.Contexts, func(context Context) bool { return context.Name == name })
	if index < 0 {
		return Context{}, false
	}

	return file.Contexts[index], true
}

// Account finds an account by name.
func (file File) Account(name string) (Account, bool) {
	index := slices.IndexFunc(file.Accounts, func(account Account) bool { return account.Name == name })
	if index < 0 {
		return Account{}, false
	}

	return file.Accounts[index], true
}

// Controller finds a controller by name.
func (file File) Controller(name string) (Controller, bool) {
	index := slices.IndexFunc(file.Controllers, func(controller Controller) bool { return controller.Name == name })
	if index < 0 {
		return Controller{}, false
	}

	return file.Controllers[index], true
}

// ContextNames returns the context names in sorted order.
func (file File) ContextNames() []string {
	names := make([]string, 0, len(file.Contexts))
	for _, context := range file.Contexts {
		names = append(names, context.Name)
	}

	slices.Sort(names)

	return names
}

// SetContext adds the context or replaces the one with the same name.
func (file *File) SetContext(context Context) {
	index := slices.IndexFunc(file.Contexts, func(existing Context) bool { return existing.Name == context.Name })
	if index < 0 {
		file.Contexts = append(file.Contexts, context)
		return
	}

	file.Contexts[index] = context
}

// SetAccount adds the account or replaces the one with the same name.
func (file *File) SetAccount(account Account) {
	index := slices.IndexFunc(file.Accounts, func(existing Account) bool { return existing.Name == account.Name })
	if index < 0 {
		file.Accounts = append(file.Accounts, account)
		return
	}

	file.Accounts[index] = account
}

// SetController adds the controller or replaces the one with the same name.
func (file *File) SetController(controller Controller) {
	index := slices.IndexFunc(file.Controllers, func(existing Controller) bool { return existing.Name == controller.Name })
	if index < 0 {
		file.Controllers = append(file.Controllers, controller)
		return
	}

	file.Controllers[index] = controller
}

// DeleteContext removes a context and reports whether it existed. Accounts
// and controllers no other context uses are removed with it; their names are
// returned so the caller can delete the accounts' secrets. The current
// context is cleared when it was the deleted one.
func (file *File) DeleteContext(name string) (removedAccounts []string, existed bool) {
	context, found := file.Context(name)
	if !found {
		return nil, false
	}

	file.Contexts = slices.DeleteFunc(file.Contexts, func(existing Context) bool { return existing.Name == name })

	if file.CurrentContext == name {
		file.CurrentContext = ""
	}

	accountUsed := slices.ContainsFunc(file.Contexts, func(existing Context) bool { return existing.Account == context.Account })
	if !accountUsed {
		file.Accounts = slices.DeleteFunc(file.Accounts, func(existing Account) bool { return existing.Name == context.Account })
		removedAccounts = append(removedAccounts, context.Account)
	}

	controllerUsed := slices.ContainsFunc(file.Contexts, func(existing Context) bool { return existing.Controller == context.Controller })
	if !controllerUsed {
		file.Controllers = slices.DeleteFunc(file.Controllers, func(existing Controller) bool { return existing.Name == context.Controller })
	}

	return removedAccounts, true
}

// RenameContext renames a context, keeping it current when it was.
func (file *File) RenameContext(from, to string) humane.Error {
	index := slices.IndexFunc(file.Contexts, func(context Context) bool { return context.Name == from })
	if index < 0 {
		return humane.New(fmt.Sprintf("Context %q does not exist.", from), "List your contexts with `unifi ctx get`.")
	}

	if _, taken := file.Context(to); taken {
		return humane.New(fmt.Sprintf("A context named %q already exists.", to),
			"Choose another name, or delete the existing context first with `unifi ctx delete`.")
	}

	file.Contexts[index].Name = to

	if file.CurrentContext == from {
		file.CurrentContext = to
	}

	return nil
}

// Validate checks the file for inconsistencies a hand edit can introduce.
func (file File) Validate() humane.Error {
	if file.APIVersion != "" && file.APIVersion != api.ConfigAPIVersion {
		return humane.New(fmt.Sprintf("The configuration has the unsupported apiVersion %q.", file.APIVersion),
			fmt.Sprintf("Set apiVersion to %q.", api.ConfigAPIVersion),
			"Upgrade unifi-cli if a newer version wrote this file.")
	}

	seen := map[string]bool{}
	for _, context := range file.Contexts {
		if strings.TrimSpace(context.Name) == "" {
			return humane.New("The configuration contains a context without a name.",
				"Give every entry under `contexts` a `name`.")
		}

		if seen[context.Name] {
			return humane.New(fmt.Sprintf("The configuration defines the context %q more than once.", context.Name),
				"Remove or rename the duplicate entry under `contexts`.")
		}

		seen[context.Name] = true
	}

	for _, account := range file.Accounts {
		if account.Type != AccountCloud && account.Type != AccountLocal {
			return humane.New(fmt.Sprintf("Account %q has the unknown type %q.", account.Name, account.Type),
				"Set the account's `type` to \"cloud\" or \"local\".")
		}
	}

	return nil
}

// joinOrNone joins names for a message, or says that there are none.
func joinOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}

	return strings.Join(names, ", ")
}
