package dashboard

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// TickForTest returns two refresh ticks, which only this package can
// construct.
func TickForTest() []tea.Msg {
	return []tea.Msg{tickMsg{}, tickMsg{}}
}

// ArrangementsForTest returns how often a model planned its layout.
func ArrangementsForTest(model Model) int {
	return model.arrangements
}

// CanvasStateForTest returns a text that changes whenever a model builds
// the drawing of its Topology tab from something new.
func CanvasStateForTest(model Model) string {
	state := model.canvasFor

	return fmt.Sprint(state.version, state.theme, state.width, state.height, state.clients, state.layout, state.loading)
}
