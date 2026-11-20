package sse

import (
	"sync"
	"time"
)

const (
	// defaultEventStreamRate is the per-connection cap used when the config
	// carries none (zero value), so a hand-built SSEConfig never drops everything.
	defaultEventStreamRate = 100

	// eventOverCapGrace is how long a per-event stream may keep being refused
	// before it is closed as a consumer the server cannot serve.
	eventOverCapGrace = 30 * time.Second
	// eventOverCapGap is the quiet time after which a refusal starts a new
	// over-cap episode instead of extending the current one.
	eventOverCapGap = time.Second
)

// eventLimiter is the per-connection token bucket of a per-event stream. It
// holds a constant amount of state: dropped events are counted, never queued.
type eventLimiter struct {
	mu     sync.Mutex
	now    func() time.Time
	rate   float64 // tokens per second, also the burst
	tokens float64
	last   time.Time

	// overSince and lastDeny track the current over-cap episode.
	overSince time.Time
	lastDeny  time.Time
}

func newEventLimiter(rate int, now func() time.Time) *eventLimiter {
	if rate < 1 {
		rate = defaultEventStreamRate
	}
	return &eventLimiter{now: now, rate: float64(rate), tokens: float64(rate), last: now()}
}

// allow takes one token. When refused, sustained reports whether the stream has
// been over the cap for longer than eventOverCapGrace.
func (l *eventLimiter) allow() (ok, sustained bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.tokens += now.Sub(l.last).Seconds() * l.rate
	if l.tokens > l.rate {
		l.tokens = l.rate
	}
	l.last = now

	if l.tokens >= 1 {
		l.tokens--
		return true, false
	}

	if l.lastDeny.IsZero() || now.Sub(l.lastDeny) > eventOverCapGap {
		l.overSince = now
	}
	l.lastDeny = now
	return false, now.Sub(l.overSince) >= eventOverCapGrace
}
