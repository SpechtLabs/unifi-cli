package query

import (
	"strings"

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

	index, resolveErr := resolve("administrator", "unifi users get", reference, candidates)
	if resolveErr != nil {
		// The shared advice speaks of MAC and IP addresses, which
		// administrators do not have.
		advice := []string{"Refer to an administrator by login name or e-mail address."}

		for _, line := range resolveErr.Advice() {
			if !strings.Contains(line, "MAC address") {
				advice = append(advice, line)
			}
		}

		return api.Admin{}, humane.New(resolveErr.Error(), advice...)
	}

	return admins[index], nil
}
