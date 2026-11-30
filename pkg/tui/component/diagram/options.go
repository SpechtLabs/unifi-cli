package diagram

// defaultMaxBoxWidth is the widest a node's box is drawn, border included.
const defaultMaxBoxWidth = 28

// minBoxWidth is the narrowest a node's box is drawn, border included.
const minBoxWidth = 7

// Layout selects how a diagram arranges its nodes.
type Layout string

const (
	// LayoutAuto draws top-down when that fits the width and indented
	// otherwise. It is the default.
	LayoutAuto Layout = "auto"

	// LayoutTopDown puts the root on top and every node's children side by
	// side beneath it, with each subtree centered under its parent.
	LayoutTopDown Layout = "top-down"

	// LayoutIndented stacks the nodes downward and indents children to the
	// right of their parent, which needs far less width.
	LayoutIndented Layout = "indented"
)

// options holds a diagram's content and presentation switches.
type options struct {
	root        *Node
	layout      Layout
	maxBoxWidth int
	empty       string
}

// Option configures a Diagram.
type Option func(*options)

// WithRoot supplies the root node and, through its children, the tree.
func WithRoot(root Node) Option {
	return func(options *options) { options.root = &root }
}

// WithLayout selects the layout. The default is LayoutAuto.
func WithLayout(layout Layout) Option {
	return func(options *options) { options.layout = layout }
}

// WithMaxBoxWidth sets the widest a node's box is drawn, border included.
// Longer titles are truncated. The default is 28.
func WithMaxBoxWidth(width int) Option {
	return func(options *options) { options.maxBoxWidth = max(minBoxWidth, width) }
}

// WithEmptyMessage supplies the text shown instead of a diagram without a
// root.
func WithEmptyMessage(message string) Option {
	return func(options *options) { options.empty = message }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{layout: LayoutAuto, maxBoxWidth: defaultMaxBoxWidth}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
