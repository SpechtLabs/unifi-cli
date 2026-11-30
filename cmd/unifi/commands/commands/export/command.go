// Package export implements `unifi export`: dumping the configuration of a
// site as manifests that `unifi apply` accepts.
//
//	command.go  the command
//	options.go  its collaborators
package export

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// flags holds the flags of `unifi export`.
type flags struct {
	file            string
	directory       string
	allSites        bool
	keepIDs         bool
	skipUnavailable bool
	showSecrets     bool
	includeSystem   bool
}

// exported is what an export collected.
type exported struct {
	manifests []api.Manifest
	sites     []string
	skipped   []string
	redacted  bool
}

// NewCommand returns `unifi export`.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	exportFlags := &flags{}

	cmd := &cobra.Command{
		Use:   "export [kind...]",
		Short: "Dump the site's configuration as manifests",
		Long: "Dump the configuration of the site as manifests, ready for version control\n" +
			"and for `unifi apply`. Without arguments every kind is exported; name kinds\n" +
			"to export only those (see `unifi resources get`).\n\n" +
			"By default the manifests go to standard output as a YAML stream led by a\n" +
			"comment that names the site and the controller version;\n" +
			"`--output json` prints a JSON array instead. `--file` writes one file,\n" +
			"`--dir` a tree of `<site>/<kind>/<name>.yaml` with one object per file\n" +
			"and a stable order, so a re-export shows up as a clean diff. `--dir` never\n" +
			"deletes files; export into an empty directory for an exact mirror.\n\n" +
			"Kinds are named by their command (`wifi`, `firewall policies`), their\n" +
			"manifest kind (`WifiBroadcast`) or their plural (`wifi-broadcasts`).\n\n" +
			"Manifests omit the controller's object IDs and, for a single site, the\n" +
			"site name. They still refer to other objects, such as a network's firewall\n" +
			"zone, by controller ID, so an export applies to the site it came from and\n" +
			"is not portable to another site or controller yet. Objects\n" +
			"that share a name and cannot be told apart otherwise keep their ID.\n" +
			"`--keep-ids` keeps all IDs, `--all-sites` exports every site and records\n" +
			"each object's site in metadata.site.\n\n" +
			"What is not your configuration is left out: objects the system defines\n" +
			"and does not let you change (`--include-system` keeps them) and hotspot\n" +
			"vouchers (name the kind to export them: `unifi export vouchers`).\n\n" +
			"Secrets such as WiFi passphrases, RADIUS secrets and VPN keys are written\n" +
			"as `<redacted>`, which `unifi apply` reads as \"keep the value the\n" +
			"controller has\"; such an export restores everything but the secrets.\n" +
			"`--show-secrets` writes the real values: they then sit in your terminal\n" +
			"or file in plain text. Files are written readable only by you; keep them\n" +
			"out of public repositories.",
		Example: "  unifi export\n" +
			"  unifi export networks wifi-broadcasts --output json\n" +
			"  unifi export --file site.yaml\n" +
			"  unifi export --dir config/ --all-sites\n" +
			"  unifi export wifi \"firewall policies\" --skip-unavailable\n" +
			"  unifi export | unifi diff -f -",
		GroupID:           support.GroupConfig,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completion.KindNames(cfg.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, cfg, exportFlags, args)
		},
	}

	commandFlags := cmd.Flags()
	commandFlags.StringVar(&exportFlags.file, "file", "", "write the manifests to this `file` instead of standard output")
	commandFlags.StringVar(&exportFlags.directory, "dir", "", "write one file per object below this `directory`")
	commandFlags.BoolVar(&exportFlags.allSites, "all-sites", false, "export every site of the controller")
	commandFlags.BoolVar(&exportFlags.keepIDs, "keep-ids", false, "keep the controller's object IDs in metadata.id")
	commandFlags.BoolVar(&exportFlags.showSecrets, "show-secrets", false, "write secrets in plain text instead of <redacted>; they end up in your terminal or file")
	commandFlags.BoolVar(&exportFlags.includeSystem, "include-system", false, "also export objects the system defines and nobody can change")
	commandFlags.BoolVar(&exportFlags.skipUnavailable, "skip-unavailable", false, "skip kinds the controller cannot list instead of failing")

	cmd.MarkFlagsMutuallyExclusive("file", "dir")
	_ = cmd.MarkFlagFilename("file", "yaml", "yml", "json")
	_ = cmd.MarkFlagDirname("dir")

	return cmd
}

// run collects the manifests and writes them where the flags say.
func run(cmd *cobra.Command, cfg *config, exportFlags *flags, kinds []string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Exporting the configuration").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	collected, collectErr := collect(scope, session, exportFlags, kinds)
	if collectErr != nil {
		return collectErr
	}

	if len(collected.skipped) > 0 {
		scope.Note(notice.Warning(scope.Theme,
			fmt.Sprintf("Skipped %s the controller could not list: %s.",
				format.Plural(len(collected.skipped), "kind", "kinds"), strings.Join(collected.skipped, ", ")),
			"These kinds use APIs this controller, or the connection to it, does not offer.").Render(scope.Width))
	}

	encoding := manifest.EncodingYAML
	if scope.Format == output.JSON {
		encoding = manifest.EncodingJSON
	}

	switch {
	case exportFlags.directory != "":
		return writeTree(scope, cfg, session, exportFlags.directory, collected, encoding)
	case exportFlags.file != "":
		if writeErr := manifest.WriteFile(exportFlags.file, collected.manifests, encoding, header(scope, session, collected)); writeErr != nil {
			return writeErr
		}

		// The notice is not part of the export: it goes to the diagnostics
		// stream, whatever the output format.
		scope.Note(notice.Success(scope.Theme,
			fmt.Sprintf("Exported %s to %s.", format.Plural(len(collected.manifests), "object", "objects"), exportFlags.file),
			fmt.Sprintf("Compare it with the site at any time: `unifi diff -f %s`.", shellQuote(exportFlags.file))).Render(scope.Width))

		return nil
	}

	return manifest.Encode(cmd.OutOrStdout(), collected.manifests, encoding, header(scope, session, collected))
}

// writeTree writes one file per object and reports the result.
func writeTree(scope *support.Scope, cfg *config, session app.Session, directory string, collected exported, encoding manifest.Encoding) humane.Error {
	files, writeErr := manifest.WriteTree(directory, collected.manifests, cfg.application.Registry(), encoding, session.Site.Name)
	if writeErr != nil {
		return writeErr
	}

	scope.Note(notice.Success(scope.Theme,
		fmt.Sprintf("Exported %s into %s below %s.",
			format.Plural(len(collected.manifests), "object", "objects"), format.Plural(len(files), "file", "files"), directory),
		fmt.Sprintf("Compare them with the site at any time: `unifi diff -f %s --recursive`.", shellQuote(directory))).Render(scope.Width))

	return nil
}

// shellQuote quotes a path for a command the user can paste into a shell.
func shellQuote(path string) string {
	if path != "" && !strings.ContainsAny(path, " \t'\"$`\\*?&|;<>()") {
		return path
	}

	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// collect exports the selected site, or every site with --all-sites.
func collect(scope *support.Scope, session app.Session, exportFlags *flags, kinds []string) (exported, humane.Error) {
	sites := []api.Site{session.Site}
	if exportFlags.allSites {
		sites = session.Sites
	}

	collected := exported{manifests: []api.Manifest{}, redacted: !exportFlags.showSecrets}

	for _, site := range sites {
		manifests, skipped, exportErr := manifest.Export(scope.Context(), session.Client, site, scope.App.Registry(), manifest.ExportOptions{
			Kinds:           kinds,
			KeepIDs:         exportFlags.keepIDs,
			ShowSecrets:     exportFlags.showSecrets,
			IncludeSystem:   exportFlags.includeSystem,
			SkipUnavailable: exportFlags.skipUnavailable,
		})
		if exportErr != nil {
			return exported{}, exportErr
		}

		for _, document := range manifests {
			// A single-site export stays portable: without a site, the
			// manifests apply to whichever site is selected.
			if !exportFlags.allSites {
				document.Metadata.Site = ""
			}

			collected.manifests = append(collected.manifests, document)
		}

		collected.sites = append(collected.sites, site.Name)
		collected.skipped = mergeSkipped(collected.skipped, skipped)
	}

	return collected, nil
}

// mergeSkipped adds the kinds of skipped descriptors to names, once each.
func mergeSkipped(names []string, skipped []resource.Descriptor) []string {
	for _, descriptor := range skipped {
		kind := string(descriptor.Kind)

		known := false

		for _, name := range names {
			known = known || name == kind
		}

		if !known {
			names = append(names, kind)
		}
	}

	return names
}

// header returns the comment that leads a YAML export: where the manifests
// came from and when.
func header(scope *support.Scope, session app.Session, collected exported) string {
	label := "Site:       "
	if len(collected.sites) > 1 {
		label = "Sites:      "
	}

	controller := session.Resolved.Controller.Name
	if info, infoErr := scope.App.ControllerInfo(scope.Context(), session); infoErr == nil && info.ApplicationVersion != "" {
		controller += " (UniFi Network " + info.ApplicationVersion + ")"
	}

	lines := []string{
		"unifi-cli export",
		label + strings.Join(collected.sites, ", "),
		"Controller: " + controller,
		fmt.Sprintf("Objects:    %d", len(collected.manifests)),
		"",
		"Apply with `unifi apply -f <file>`; compare with `unifi diff -f <file>`.",
	}

	if collected.redacted {
		lines = append(lines, "Secrets read "+manifest.Redacted+": apply keeps the values the controller has.")
	}

	return strings.Join(lines, "\n")
}
