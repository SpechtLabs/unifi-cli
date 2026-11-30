package transport

import (
	"context"
	"slices"
	"sync"
)

// limiter bounds how many requests a client has in flight. The bound shrinks
// when the server rate limits the client and stays shrunk, so a throttled
// client stops sending bursts for the rest of the process.
type limiter struct {
	mutex   sync.Mutex
	limit   int
	active  int
	waiting []chan struct{}
}

func newLimiter(limit int) *limiter {
	return &limiter{limit: limit}
}

// acquire waits for a free slot. It reports false when ctx ended first.
func (limiter *limiter) acquire(ctx context.Context) bool {
	turn := limiter.enter()
	if turn == nil {
		return true
	}

	select {
	case <-turn:
		return true
	case <-ctx.Done():
		limiter.leave(turn)

		return false
	}
}

// enter takes a slot, or queues the caller and returns the channel that is
// closed when its turn has come.
func (limiter *limiter) enter() chan struct{} {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	if limiter.active < limiter.limit {
		limiter.active++

		return nil
	}

	turn := make(chan struct{})
	limiter.waiting = append(limiter.waiting, turn)

	return turn
}

// leave withdraws a queued caller. When its turn came in the same instant,
// the slot it was given is passed on.
func (limiter *limiter) leave(turn chan struct{}) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	index := slices.Index(limiter.waiting, turn)
	if index >= 0 {
		limiter.waiting = slices.Delete(limiter.waiting, index, index+1)

		return
	}

	limiter.active--
	limiter.admit()
}

// release frees a slot.
func (limiter *limiter) release() {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	limiter.active--
	limiter.admit()
}

// admit gives free slots to queued callers. The caller holds the lock.
func (limiter *limiter) admit() {
	for limiter.active < limiter.limit && len(limiter.waiting) > 0 {
		limiter.active++
		close(limiter.waiting[0])
		limiter.waiting = limiter.waiting[1:]
	}
}

// throttle halves the bound, down to one. It returns the new bound and
// whether it changed.
func (limiter *limiter) throttle() (int, bool) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	if limiter.limit <= 1 {
		return limiter.limit, false
	}

	limiter.limit = max(limiter.limit/2, 1)

	return limiter.limit, true
}

// bound returns the current limit.
func (limiter *limiter) bound() int {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	return limiter.limit
}
