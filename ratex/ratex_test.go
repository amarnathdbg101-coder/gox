package ratex_test

import (
	"testing"
	"time"

	"github.com/amarnathdbg101-coder/gox/ratex"
)

func TestSlidingWindow(t *testing.T) {
	sw := ratex.NewSlidingWindow(3, 100*time.Millisecond)

	if !sw.Allow("user1") || !sw.Allow("user1") || !sw.Allow("user1") {
		t.Fatalf("expected 3 requests allowed")
	}

	if sw.Allow("user1") {
		t.Fatalf("expected 4th request to be rejected")
	}

	sw.Reset("user1")
	if !sw.Allow("user1") {
		t.Fatalf("expected request allowed after Reset")
	}
}

func TestTokenBucketAndLeaky(t *testing.T) {
	tb := ratex.NewTokenBucket(10, 2)
	if !tb.Allow() || !tb.Allow() {
		t.Fatalf("expected 2 burst tokens allowed")
	}
	if tb.Allow() {
		t.Fatalf("expected 3rd token to be rejected before refill")
	}

	lb := ratex.NewLeakyBucket(2, 5)
	if !lb.Allow() || !lb.Allow() {
		t.Fatalf("expected 2 units allowed into leaky bucket")
	}
	if lb.Allow() {
		t.Fatalf("expected 3rd unit to overflow leaky bucket")
	}
}

func TestKeyedLimiter(t *testing.T) {
	kl := ratex.NewKeyedLimiter(10, 2)
	if !kl.Allow("ip_1") || !kl.Allow("ip_1") {
		t.Fatalf("expected 2 requests allowed for ip_1")
	}
	if kl.Allow("ip_1") {
		t.Fatalf("expected 3rd request rejected for ip_1")
	}

	if !kl.Allow("ip_2") {
		t.Fatalf("expected ip_2 to be independent and allowed")
	}
}
