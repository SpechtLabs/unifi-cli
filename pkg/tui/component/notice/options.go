package notice

// options holds a notice's content.
type options struct {
	kind    Kind
	message string
	details []string
	hints   []string
	advice  []string
	causes  []string
}

// Option configures a Notice.
type Option func(*options)

// WithKind sets the kind of the notice, which selects its mark and tone.
// The default is KindInfo.
func WithKind(kind Kind) Option {
	return func(options *options) { options.kind = kind }
}

// WithMessage supplies the headline.
func WithMessage(message string) Option {
	return func(options *options) { options.message = message }
}

// WithDetails supplies further lines shown under the headline.
func WithDetails(details ...string) Option {
	return func(options *options) { options.details = details }
}

// WithHints supplies follow-up suggestions shown muted under the notice,
// such as the next command to run.
func WithHints(hints ...string) Option {
	return func(options *options) { options.hints = hints }
}

// WithAdvice supplies the advice of a humane error, shown as a bulleted
// "Advice:" block.
func WithAdvice(advice ...string) Option {
	return func(options *options) { options.advice = advice }
}

// WithCauses supplies the cause chain of a humane error, outermost first,
// shown as a "Caused by:" block.
func WithCauses(causes ...string) Option {
	return func(options *options) { options.causes = causes }
}

// resolveOptions applies the option functions over the defaults; nil
// options are ignored.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{kind: KindInfo}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	return resolved
}
