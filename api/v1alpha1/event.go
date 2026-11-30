package v1alpha1

import "time"

// EventSeverity ranks an event.
type EventSeverity string

// The event severities.
const (
	SeverityInfo     EventSeverity = "info"
	SeverityWarning  EventSeverity = "warning"
	SeverityCritical EventSeverity = "critical"
)

// EventCategory selects a stream of the controller's system log.
type EventCategory string

// The event categories.
const (
	CategoryAll      EventCategory = ""
	CategoryDevice   EventCategory = "device"
	CategoryClient   EventCategory = "client"
	CategorySecurity EventCategory = "security"
	CategoryAdmin    EventCategory = "admin"
	CategoryUpdate   EventCategory = "update"
	CategorySystem   EventCategory = "system"
)

// Event is one entry of the controller's system log. Administrative
// activity (the audit log) is the CategoryAdmin stream.
type Event struct {
	// ID is the event's identifier.
	ID string `json:"id" yaml:"id"`

	// Time is when the event happened.
	Time time.Time `json:"time" yaml:"time"`

	// Category is the stream the event belongs to.
	Category EventCategory `json:"category" yaml:"category"`

	// Severity ranks the event.
	Severity EventSeverity `json:"severity" yaml:"severity"`

	// Key is the controller's event key, for example "EVT_SW_Lost_Contact".
	Key string `json:"key" yaml:"key"`

	// Message is the human-readable description.
	Message string `json:"message" yaml:"message"`

	// Subject names the device, client or admin the event is about.
	Subject string `json:"subject,omitempty" yaml:"subject,omitempty"`

	// Actor names the administrator who caused an audit event.
	Actor string `json:"actor,omitempty" yaml:"actor,omitempty"`
}

// EventQuery narrows an event listing.
type EventQuery struct {
	// Category selects a stream; CategoryAll selects every stream.
	Category EventCategory `json:"category,omitempty" yaml:"category,omitempty"`

	// Since drops events older than this instant when non-zero.
	Since time.Time `json:"since" yaml:"since"`

	// Limit caps the number of events; zero means the default of 100.
	Limit int `json:"limit,omitempty" yaml:"limit,omitempty"`
}
