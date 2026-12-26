package api

import (
	"sync"
	"time"
)

type window struct {
	count int
	start time.Time
}

type limiter struct {
	mu    sync.Mutex
	most  int
	span  time.Duration
	seen  map[string]window
	now   func() time.Time
	swept time.Time
}

func newLimiter(most int, span time.Duration, now func() time.Time) *limiter {
	return &limiter{most: most, span: span, seen: map[string]window{}, now: now, swept: now()}
}

func (l *limiter) take(key string) (wait int, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.current(key)
	if w.count >= l.most {
		return l.remaining(w), false
	}
	w.count++
	l.seen[key] = w
	return 0, true
}

func (l *limiter) full(key string) (wait int, full bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.current(key)
	return l.remaining(w), w.count >= l.most
}

func (l *limiter) clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}

func (l *limiter) current(key string) window {
	now := l.now()
	if now.Sub(l.swept) > l.span {
		for k, w := range l.seen {
			if now.Sub(w.start) >= l.span {
				delete(l.seen, k)
			}
		}
		l.swept = now
	}
	w, ok := l.seen[key]
	if !ok || now.Sub(w.start) >= l.span {
		return window{start: now}
	}
	return w
}

func (l *limiter) remaining(w window) int {
	return int((l.span - l.now().Sub(w.start) + time.Second - 1) / time.Second)
}
