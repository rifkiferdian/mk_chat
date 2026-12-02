package security

import (
	"strconv"
	"sync"
	"time"
)

type loginAttempt struct {
	count int
	reset time.Time
}
type LoginLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempt
	limit    int
	window   time.Duration
	now      func() time.Time
}

func NewLoginLimiter(limit int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{attempts: make(map[string]loginAttempt), limit: limit, window: window, now: time.Now}
}
func (l *LoginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	a, ok := l.attempts[key]
	if !ok || !now.Before(a.reset) {
		l.attempts[key] = loginAttempt{count: 1, reset: now.Add(l.window)}
		l.cleanup(now)
		return true
	}
	if a.count >= l.limit {
		return false
	}
	a.count++
	l.attempts[key] = a
	return true
}
func (l *LoginLimiter) Reset(key string) { l.mu.Lock(); delete(l.attempts, key); l.mu.Unlock() }
func (l *LoginLimiter) RetryAfter(key string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	remaining := l.attempts[key].reset.Sub(l.now())
	if remaining < time.Second {
		remaining = time.Second
	}
	return strconv.Itoa(int(remaining.Round(time.Second).Seconds()))
}
func (l *LoginLimiter) cleanup(now time.Time) {
	if len(l.attempts) < 10000 {
		return
	}
	for key, a := range l.attempts {
		if !now.Before(a.reset) {
			delete(l.attempts, key)
		}
	}
}
