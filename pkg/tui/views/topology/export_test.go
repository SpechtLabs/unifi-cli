package topology

import tea "charm.land/bubbletea/v2"

// TickForTest returns a refresh tick, which only this package can
// construct.
func TickForTest() tea.Msg {
	return tickMsg{}
}

// Offset returns the line a model's canvas is scrolled to.
func (model Model) Offset() int {
	_, line := model.canvas.Offset()

	return line
}

// HorizontalOffset returns the column a model's canvas is scrolled to.
func (model Model) HorizontalOffset() int {
	column, _ := model.canvas.Offset()

	return column
}

// ShowsClients reports whether a model draws the clients.
func (model Model) ShowsClients() bool {
	return model.clients
}
