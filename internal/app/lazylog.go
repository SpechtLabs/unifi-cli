package app

import (
	"context"
	"log/slog"
	"sync"
)

// lazyLog opens the application log when the first record is written. Most
// commands log nothing, and the ones that run on every prompt and every Tab
// press should not create or open a file for a log they do not write.
type lazyLog struct {
	// level decides which records are written, without opening the log.
	level slog.Leveler

	// open opens the log and returns its handler.
	open func() slog.Handler

	once    sync.Once
	mu      sync.Mutex
	handler slog.Handler
}

// opened returns the handler of the log, opening it on first use.
func (log *lazyLog) opened() slog.Handler {
	log.once.Do(func() {
		handler := log.open()

		log.mu.Lock()
		defer log.mu.Unlock()

		log.handler = handler
	})

	return log.peek()
}

// peek returns the handler of the log if it is open, and nil otherwise.
func (log *lazyLog) peek() slog.Handler {
	log.mu.Lock()
	defer log.mu.Unlock()

	return log.handler
}

// lazyHandler is a slog.Handler in front of a lazyLog. Attributes and groups
// added with a logger's With are remembered and applied to the real handler
// once the log is open.
type lazyHandler struct {
	log *lazyLog

	// derive are the WithAttrs and WithGroup calls made on this handler, in
	// order.
	derive []func(slog.Handler) slog.Handler

	once    sync.Once
	handler slog.Handler
}

var _ slog.Handler = (*lazyHandler)(nil)

// Enabled implements slog.Handler without opening the log: before the first
// record the level alone decides, afterwards the opened log does.
func (handler *lazyHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if level < handler.log.level.Level() {
		return false
	}

	if opened := handler.log.peek(); opened != nil {
		return opened.Enabled(ctx, level)
	}

	return true
}

// Handle implements slog.Handler: the first record opens the log.
func (handler *lazyHandler) Handle(ctx context.Context, record slog.Record) error {
	handler.once.Do(func() {
		handler.handler = handler.log.opened()

		for _, derive := range handler.derive {
			handler.handler = derive(handler.handler)
		}
	})

	return handler.handler.Handle(ctx, record)
}

// WithAttrs implements slog.Handler.
func (handler *lazyHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler.derived(func(next slog.Handler) slog.Handler { return next.WithAttrs(attrs) })
}

// WithGroup implements slog.Handler.
func (handler *lazyHandler) WithGroup(name string) slog.Handler {
	return handler.derived(func(next slog.Handler) slog.Handler { return next.WithGroup(name) })
}

// derived returns a handler with one more derivation.
func (handler *lazyHandler) derived(derive func(slog.Handler) slog.Handler) *lazyHandler {
	chain := make([]func(slog.Handler) slog.Handler, 0, len(handler.derive)+1)
	chain = append(append(chain, handler.derive...), derive)

	return &lazyHandler{log: handler.log, derive: chain}
}
