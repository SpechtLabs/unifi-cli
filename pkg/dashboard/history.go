package dashboard

// DefaultHistorySize is the number of live samples a History keeps unless
// told otherwise: ten minutes at the default refresh of five seconds.
const DefaultHistorySize = 120

// History is a ring buffer of live samples, kept across refreshes so the
// graphs can show what happened since the dashboard was opened. The zero
// value is not usable; create one with NewHistory.
type History struct {
	samples []Sample
	next    int
	full    bool
}

// NewHistory returns a history that keeps the last size samples. A size of
// zero or less keeps DefaultHistorySize.
func NewHistory(size int) *History {
	if size <= 0 {
		size = DefaultHistorySize
	}

	return &History{samples: make([]Sample, size)}
}

// Record appends a sample, dropping the oldest once the history is full. A
// sample older than or as old as the newest one is ignored, so replaying a
// snapshot does not duplicate it.
func (history *History) Record(sample Sample) {
	if history.Len() > 0 && !sample.Time.After(history.newest().Time) {
		return
	}

	history.samples[history.next] = sample
	history.next = (history.next + 1) % len(history.samples)

	if history.next == 0 {
		history.full = true
	}
}

// Len returns the number of recorded samples.
func (history *History) Len() int {
	if history.full {
		return len(history.samples)
	}

	return history.next
}

// Samples returns a copy of the recorded samples, oldest first.
func (history *History) Samples() []Sample {
	samples := make([]Sample, 0, history.Len())

	if history.full {
		samples = append(samples, history.samples[history.next:]...)
	}

	return append(samples, history.samples[:history.next]...)
}

// Reset drops every sample, as when the site changes.
func (history *History) Reset() {
	history.next, history.full = 0, false
}

// newest returns the most recent sample. The history must not be empty.
func (history *History) newest() Sample {
	index := (history.next - 1 + len(history.samples)) % len(history.samples)

	return history.samples[index]
}
