package query

import (
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// FindAdmin resolves a reference (login name, e-mail address or ID) to one
// administrator.
func FindAdmin(admins []api.Admin, reference string) (api.Admin, humane.Error) {
	candidates := make([]candidate, 0, len(admins))
	for index, admin := range admins {
		candidates = append(candidates, candidate{
			index: index, name: admin.Name,
			keys: []string{admin.Name, admin.Email, admin.ID},
		})
	}

	index, resolveErr := resolve(kind{
		noun: "administrator", plural: "administrators", listCommand: "unifi users get",
		identifiers: "login name, e-mail address or ID", distinct: "the full login name or the e-mail address",
	}, reference, candidates)
	if resolveErr != nil {
		return api.Admin{}, resolveErr
	}

	return admins[index], nil
}
