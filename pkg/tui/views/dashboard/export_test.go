package dashboard

import tea "charm.land/bubbletea/v2"

// TickForTest returns two refresh ticks, which only this package can
// construct.
func TickForTest() []tea.Msg {
	return []tea.Msg{tickMsg{}, tickMsg{}}
}
