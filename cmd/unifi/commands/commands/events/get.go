package events

import (
	"fmt"
	"strings"
	"sync"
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
			"or a bare word that matches any text field. Fields:\n\n" + support.FieldList(query.EventFields()) + "\n\n" +
			"With --follow the log is printed oldest first and the command keeps\n" +
			"running, printing new events as they happen until you press Ctrl-C.\n" +
			"Ctrl-C is how a follow ends, so the command then exits with status 0;\n" +
			"it exits with an error only when the log can no longer be read. With\n" +
			"`--output json` it writes one JSON object per line.",
		Example: "  unifi events get\n" +
			"  unifi events get --since 2h --severity warning\n" +
			"  unifi events get --category security --limit 10\n" +
			"  unifi events get --audit --since 7d\n" +
			"  unifi events get --filter 'subject=\"AP Garden\"' --output wide\n" +
			"  unifi events get --follow\n" +
			"  unifi events get -f --category device --output json",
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
	flags.StringVar(&cfg.filter, "filter", "", "filter expression, such as 'subject=\"Core Switch\"'")
	flags.BoolVarP(&cfg.follow, "follow", "f", false, "keep running and print new events as they happen, until Ctrl-C")
	flags.DurationVar(&cfg.interval, "interval", defaultInterval, "how often --follow asks for new events")

	_ = cmd.RegisterFlagCompletionFunc("category", completion.Fixed(query.EventCategories()...))
	_ = cmd.RegisterFlagCompletionFunc("severity", completion.Fixed(query.EventSeverities()...))
	_ = cmd.RegisterFlagCompletionFunc("since", completion.Fixed("15m", "1h", "2h", "24h", "7d"))
	_ = cmd.RegisterFlagCompletionFunc("interval", completion.Fixed("2s", "5s", "10s", "30s"))
	_ = cmd.RegisterFlagCompletionFunc("filter", completion.Filter(query.EventFields()))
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

	defer scope.Working("Reading the log").Stop()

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
		// A follow waits for as long as it runs: that is not progress.
		scope.StopProgress()

		return follow(scope, session, selected, cfg.interval, viewOptions)
	}

	events, eventsErr := selected.fetch(scope, session)
	if eventsErr != nil {
		return eventsErr
	}

	return scope.Emit(events, func() string {
		return scope.Table(eventsview.Table(scope.Theme, events, viewOptions))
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

// fetch asks the controller for events and narrows them, newest first, to
// at most --limit.
func (selected selection) fetch(scope *support.Scope, session app.Session) ([]api.Event, humane.Error) {
	limit := selected.limit
	if selected.narrows() {
		limit = max(scanLimit, selected.limit)
	}

	filtered, _, fetchErr := selected.fetchSince(scope, session, selected.query.Since, limit)
	if fetchErr != nil {
		return nil, fetchErr
	}

	if len(filtered) > selected.limit {
		filtered = filtered[:selected.limit]
	}

	return filtered, nil
}

// narrows reports whether events are narrowed on this side, after the
// controller's limit was applied.
func (selected selection) narrows() bool {
	return selected.severity != "" || strings.TrimSpace(selected.filter) != ""
}

// fetchSince asks the controller for at most limit events since a point in
// time and narrows them, newest first. complete reports that the controller
// had no more than it returned; when it is false, older events inside the
// window were cut off by the limit.
func (selected selection) fetchSince(scope *support.Scope, session app.Session, since time.Time, limit int) (events []api.Event, complete bool, _ humane.Error) {
	request := selected.query
	request.Since, request.Limit = since, limit

	fetched, objects, eventsErr := selected.load(scope, session, request)
	if eventsErr != nil {
		return nil, false, eventsErr
	}

	complete = len(fetched) < limit

	filtered, filterErr := query.FilterEvents(query.EventsAtLeast(aboutTheirObject(fetched, objects), selected.severity), selected.filter)
	if filterErr != nil {
		return nil, false, filterErr
	}

	return filtered, complete, nil
}

// load asks the controller for the events of a request. For the audit log
// it asks for the whole system log of the same window at the same time: the
// audit log says who did something, but only the system log says to what,
// and the two requests do not depend on each other. objects maps the ID of
// an event to what it was about; it is empty when the system log could not
// be read, which costs the subjects, not the listing.
func (selected selection) load(scope *support.Scope, session app.Session, request api.EventQuery) (events []api.Event, objects map[string]string, _ humane.Error) {
	objects = map[string]string{}

	if !selected.audit {
		fetched, eventsErr := session.Client.Events(scope.Context(), session.Site, request)

		return fetched, objects, eventsErr
	}

	var (
		waitGroup sync.WaitGroup
		mutex     sync.Mutex
	)

	// The system log is read on the side while this goroutine reads the
	// audit log itself.
	waitGroup.Go(func() {
		acted := actedOn(scope, session, request)

		mutex.Lock()
		defer mutex.Unlock()

		objects = acted
	})

	fetched, eventsErr := session.Client.Events(scope.Context(), session.Site, request)

	waitGroup.Wait()

	mutex.Lock()
	defer mutex.Unlock()

	return fetched, objects, eventsErr
}

// actedOn reads the whole system log of an audit request's window and
// returns what each event was about, by event ID.
func actedOn(scope *support.Scope, session app.Session, request api.EventQuery) map[string]string {
	objects := map[string]string{}

	request.Category, request.Limit = api.CategoryAll, max(scanLimit, request.Limit)

	fetched, fetchErr := session.Client.Events(scope.Context(), session.Site, request)
	if fetchErr != nil {
		scope.App.Logger().Warn("system log could not be read to name what audit events were about", "error", fetchErr.Error())

		return objects
	}

	for _, event := range fetched {
		if event.ID != "" && event.Subject != "" && event.Subject != event.Actor {
			objects[event.ID] = event.Subject
		}
	}

	return objects
}

// aboutTheirObject makes the subject of an administrative event what the
// administrator acted on, wherever the event is read. The controller's audit
// log names the administrator as the subject of everything, which repeats
// the actor and hides the object; objects, from the system log, knows
// better. An event that has no object, such as a sign-in, has no subject:
// who did it is the actor.
func aboutTheirObject(events []api.Event, objects map[string]string) []api.Event {
	for index, event := range events {
		if event.Category != api.CategoryAdmin {
			continue
		}

		if object, known := objects[event.ID]; known {
			events[index].Subject = object

			continue
		}

		if event.Subject == event.Actor {
			events[index].Subject = ""
		}
	}

	return events
}
