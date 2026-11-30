package events

import (
	"fmt"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	eventsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/events"
)

// The defaults and bounds of `unifi events get`.
const (
	// defaultLimit is how many events are shown without --limit.
	defaultLimit = 50

	// defaultInterval is how often --follow asks for new events.
	defaultInterval = 5 * time.Second

	// minimumInterval keeps --follow from hammering the controller.
	minimumInterval = 100 * time.Millisecond

	// scanLimit is how many events are fetched when they are narrowed on
	// this side (--severity, --filter), so that the limit applies to the
	// matches and not to the events scanned.
	scanLimit = 1000
)

// getConfig holds the flags of `unifi events get`.
type getConfig struct {
	category string
	audit    bool
	since    string
	limit    int
	severity string
	filter   string
	follow   bool
	interval time.Duration

	application *app.App
}

// selection is the parsed form of the flags.
type selection struct {
	query    api.EventQuery
	severity api.EventSeverity
	filter   string
	limit    int
	audit    bool
}

// newGetCommand returns `unifi events get`.
func newGetCommand(opts *options) *cobra.Command {
	cfg := &getConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:     "get",
		Aliases: []string{"list", "ls"},
		Short:   "Show the system log, newest first, or follow it",
		Long: "Show the controller's system log, newest event first.\n\n" +
			"Pick a stream with --category, or pass --audit for the audit log: what\n" +
			"administrators did, and who did it. --since takes a duration to look\n" +
			"back (`30m`, `2h`, `7d`) or a point in time (`2026-03-01T08:00:00Z`,\n" +
			"`2026-03-01`). --severity keeps events of that severity and above.\n" +
			"--filter takes comma-separated terms such as `subject=\"Core Switch\"`\n" +
			"or a bare word that matches any text field. Fields: " + strings.Join(query.EventFields(), ", ") + ".\n\n" +
			"With --follow the log is printed oldest first and the command keeps\n" +
			"running, printing new events as they happen until you press Ctrl-C.\n" +
			"Ctrl-C is how a follow ends, so the command then exits with status 0;\n" +
			"it exits with an error only when the log can no longer be read. With\n" +
			"`--output json` it writes one JSON object per line.",
		Example: "  unifi events get\n" +
			"  unifi events get --since 2h --severity warning\n" +
			"  unifi events get --category security --limit 10\n" +
			"  unifi events get --audit --since 7d\n" +
			"  unifi events get -f 'subject=\"AP Garden\"' --output wide\n" +
			"  unifi events get --follow\n" +
			"  unifi events get --follow --category device --output json",
		Args:              cobra.NoArgs,
		ValidArgsFunction: completion.None,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGet(cmd, cfg)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&cfg.category, "category", "", "only this stream: "+strings.Join(query.EventCategories(), ", "))
	flags.BoolVar(&cfg.audit, "audit", false, "the audit log: what administrators did (same as --category admin)")
	flags.StringVar(&cfg.since, "since", "", "only events since a duration ago (2h, 7d) or a point in time (RFC 3339)")
	flags.IntVar(&cfg.limit, "limit", defaultLimit, "show at most this many events")
	flags.StringVar(&cfg.severity, "severity", "", "only events at least this severe: "+strings.Join(query.EventSeverities(), ", "))
	flags.StringVarP(&cfg.filter, "filter", "f", "", "filter expression, such as 'subject=\"Core Switch\"'")
	flags.BoolVar(&cfg.follow, "follow", false, "keep running and print new events as they happen, until Ctrl-C")
	flags.DurationVar(&cfg.interval, "interval", defaultInterval, "how often --follow asks for new events")

	_ = cmd.RegisterFlagCompletionFunc("category", completion.Fixed(query.EventCategories()...))
	_ = cmd.RegisterFlagCompletionFunc("severity", completion.Fixed(query.EventSeverities()...))
	_ = cmd.RegisterFlagCompletionFunc("since", completion.Fixed("15m", "1h", "2h", "24h", "7d"))
	_ = cmd.RegisterFlagCompletionFunc("interval", completion.Fixed("2s", "5s", "10s", "30s"))
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.None)
	_ = cmd.RegisterFlagCompletionFunc("limit", completion.None)

	return cmd
}

// runGet lists the system log or follows it.
func runGet(cmd *cobra.Command, cfg *getConfig) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	selected, selectErr := cfg.selection()
	if selectErr != nil {
		return selectErr
	}

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		// A follow that is interrupted has done its job, see follow; that
		// also holds while it is still connecting.
		if cfg.follow && scope.Context().Err() != nil {
			return nil
		}

		return sessionErr
	}

	viewOptions := eventsview.Options{Wide: scope.Wide(), Audit: selected.audit, Now: cfg.application.Now()}

	if cfg.follow {
		return follow(scope, session, selected, cfg.interval, viewOptions)
	}

	events, eventsErr := selected.fetch(scope, session)
	if eventsErr != nil {
		return eventsErr
	}

	return scope.Emit(events, func() string {
		return eventsview.List(scope.Theme, events, scope.Width, viewOptions)
	})
}

// selection parses and validates the flags.
func (cfg *getConfig) selection() (selection, humane.Error) {
	category, categoryErr := query.ParseEventCategory(cfg.category)
	if categoryErr != nil {
		return selection{}, categoryErr
	}

	if cfg.audit {
		if category != api.CategoryAll && category != api.CategoryAdmin {
			return selection{}, humane.New(
				fmt.Sprintf("`--audit` selects the admin category and cannot be combined with `--category %s`.", category),
				"Drop one of the two flags.")
		}

		category = api.CategoryAdmin
	}

	severity, severityErr := query.ParseEventSeverity(cfg.severity)
	if severityErr != nil {
		return selection{}, severityErr
	}

	since, sinceErr := query.ParseSince(cfg.application.Now(), cfg.since)
	if sinceErr != nil {
		return selection{}, sinceErr
	}

	if cfg.limit <= 0 {
		return selection{}, humane.New(fmt.Sprintf("`--limit %d` shows nothing.", cfg.limit),
			"Give a positive number of events, as in `--limit 20`.")
	}

	if cfg.follow && cfg.interval < minimumInterval {
		return selection{}, humane.New(fmt.Sprintf("`--interval %s` is too short.", cfg.interval),
			fmt.Sprintf("Use %s or more; the default is %s.", minimumInterval, defaultInterval))
	}

	return selection{
		query:    api.EventQuery{Category: category, Since: since, Limit: cfg.limit},
		severity: severity,
		filter:   cfg.filter,
		limit:    cfg.limit,
		audit:    category == api.CategoryAdmin,
	}, nil
}

// fetch asks the controller for events and narrows them, newest first.
func (selected selection) fetch(scope *support.Scope, session app.Session) ([]api.Event, humane.Error) {
	request := selected.query
	if selected.severity != "" || strings.TrimSpace(selected.filter) != "" {
		request.Limit = max(scanLimit, selected.limit)
	}

	events, eventsErr := session.Client.Events(scope.Context(), session.Site, request)
	if eventsErr != nil {
		return nil, eventsErr
	}

	filtered, filterErr := query.FilterEvents(query.EventsAtLeast(aboutTheirActor(events), selected.severity), selected.filter)
	if filterErr != nil {
		return nil, filterErr
	}

	if len(filtered) > selected.limit {
		filtered = filtered[:selected.limit]
	}

	return filtered, nil
}

// aboutTheirActor makes the subject of administrative events the same
// wherever they are read. The controller's system log names the device or
// client an administrator acted on as the subject, while its audit log only
// knows the administrator; the same event would otherwise show two different
// subjects depending on --audit. What was acted on stays in the message.
func aboutTheirActor(events []api.Event) []api.Event {
	for index, event := range events {
		if event.Category == api.CategoryAdmin && event.Actor != "" {
			events[index].Subject = event.Actor
		}
	}

	return events
}
