package security

import (
	"testing"
	"time"
)

func TestLoginLimiter(t *testing.T) {
	now := time.Now()
	l := NewLoginLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	if !l.Allow("key") || !l.Allow("key") {
		t.Fatal("attempt denied too early")
	}
	if l.Allow("key") {
		t.Fatal("limit not enforced")
	}
	now = now.Add(time.Minute)
	if !l.Allow("key") {
		t.Fatal("window did not reset")
	}
	l.Reset("key")
	if !l.Allow("key") {
		t.Fatal("reset failed")
	}
}
