package guard

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(0, 0)
	l := New()
	l.now = func() time.Time { return now }
	for range freeAttempts - 1 {
		l.Failed("2001:db8::1")
	}
	if l.Wait("2001:db8::1") != 0 {
		t.Fatal("waits too early")
	}
	l.Failed("2001:db8::2")
	if l.Wait("2001:db8::3") != 5*time.Second {
		t.Fatal("the same network doesn't wait:", l.Wait("2001:db8::3"))
	}
	for range 100 {
		l.Failed("2001:db8::1")
	}
	if l.Wait("2001:db8::1") != longestWait {
		t.Fatal(l.Wait("2001:db8::1"))
	}
	now = now.Add(2 * forgetAfter)
	l.Failed("2001:db8::1")
	if l.Wait("2001:db8::1") != 0 {
		t.Fatal("never forgets")
	}
}
