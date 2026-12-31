package contentfilters_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/contentfilters"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{contentfilters.NewCommand(contentfilters.WithApp(application))}
}

func TestContentFilters(t *testing.T) {
	t.Parallel()

	resourcetest.Run(t, clitest.New(t), build,
		resourcetest.Step{Args: []string{"content-filters", "get"}, WantStdout: []string{"CATEGORIES", "NETWORKS", "Ad Blocking", "Guest"}},
		resourcetest.Step{Args: []string{"content-filters", "create", "Kids", "--set", "categories=[ADVERTISEMENT]"}, WantStdout: []string{`Created the content filter "Kids".`}},
		resourcetest.Step{Args: []string{"content-filters", "get", "Kids", "--output", "json"}, WantStdout: []string{`"kind": "ContentFilter"`, `"mode": "ALWAYS"`, `"enabled": true`}},
		resourcetest.Step{Args: []string{"content-filters", "set", "Kids", "--set", "block_list=[games.example.com]"}, WantStdout: []string{"games.example.com"}},
		resourcetest.Step{Args: []string{"content-filters", "disable", "Kids", "--yes"}, WantStdout: []string{`Disabled the content filter "Kids".`}},
		resourcetest.Step{Args: []string{"content-filters", "delete", "Kids", "--yes"}, WantStdout: []string{`Deleted the content filter "Kids".`}},
		resourcetest.Step{Args: []string{"content-filters", "get"}, NotStdout: []string{"Kids"}},
	)
}
