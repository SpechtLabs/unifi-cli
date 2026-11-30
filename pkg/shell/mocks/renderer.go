package mocks

import (
	"sync"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/plain"
)

// Renderer is a mock of shell.Renderer. It records what it was asked to
// render and answers with RenderFunc, or with the plain rendering.
type Renderer struct {
	// RenderFunc overrides Render.
	RenderFunc func(blocks []shell.Block, width int) string

	mutex  sync.Mutex
	widths []int
	blocks [][]shell.Block
}

var _ shell.Renderer = (*Renderer)(nil)

// Render implements shell.Renderer.
func (renderer *Renderer) Render(blocks []shell.Block, width int) string {
	renderer.mutex.Lock()
	renderer.widths = append(renderer.widths, width)
	renderer.blocks = append(renderer.blocks, blocks)
	renderer.mutex.Unlock()

	if renderer.RenderFunc != nil {
		return renderer.RenderFunc(blocks, width)
	}

	return plain.Renderer{}.Render(blocks, width)
}

// Widths returns the widths Render was called with.
func (renderer *Renderer) Widths() []int {
	renderer.mutex.Lock()
	defer renderer.mutex.Unlock()

	return append([]int{}, renderer.widths...)
}

// Rendered returns the blocks of every Render call.
func (renderer *Renderer) Rendered() [][]shell.Block {
	renderer.mutex.Lock()
	defer renderer.mutex.Unlock()

	return append([][]shell.Block{}, renderer.blocks...)
}
