package vouchers

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Babysitter", Create: "--minutes 480 --guests 1", Set: "--minutes 240", Filter: "expired=false"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "minutes", Path: "timeLimitMinutes", Type: resourcecmd.Int, Range: resourcecmd.Between(1, 1000000), Usage: "how long the voucher grants access once activated"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "guests", Path: "authorizedGuestLimit", Type: resourcecmd.Int, Range: resourcecmd.Between(1, 1000000), Usage: "how many guests may use the voucher"}),
	}
}
