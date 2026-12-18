package obsx

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRegistryCounterGaugeAndPrometheus(t *testing.T) {
	reg := NewRegistry()
	c := reg.Counter("http_requests_total")
	g := reg.Gauge("active_connections")
	h := reg.Histogram("request_duration_ms")

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				c.Inc()
			}
		}()
	}
	wg.Wait()

	g.Set(12)
	g.Dec()
	if c.Value() != 800 || g.Value() != 11 {
		t.Fatalf("counter=%d gauge=%d, want 800/11", c.Value(), g.Value())
	}

	for i := 1; i <= 100; i++ {
		h.Observe(float64(i))
	}
	snap := h.Snapshot()
	if snap.Count != 100 || snap.Min != 1 || snap.Max != 100 || snap.P50 < 49 || snap.P95 < 94 || snap.P99 < 98 {
		t.Fatalf("unexpected histogram snapshot: %+v", snap)
	}

	var buf bytes.Buffer
	if err := reg.WritePrometheus(&buf); err != nil {
		t.Fatalf("WritePrometheus = %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "http_requests_total 800") || !strings.Contains(out, "active_connections 11") || !strings.Contains(out, "request_duration_ms_count 100") {
		t.Fatalf("unexpected prometheus output:\n%s", out)
	}
}

func TestHistogramRingBufferWraparoundAndTrack(t *testing.T) {
	h := NewHistogram("op_ms", 5)
	for i := 1; i <= 10; i++ {
		h.Observe(float64(i))
	}
	snap := h.Snapshot()
	// Window retains last 5 samples: 6, 7, 8, 9, 10
	if snap.Count != 10 || snap.Min != 6 || snap.Max != 10 {
		t.Fatalf("expected ring buffer min=6 max=10 count=10, got %+v", snap)
	}

	func() {
		defer Track(h)()
		time.Sleep(5 * time.Millisecond)
	}()
	if h.Snapshot().Count != 11 {
		t.Fatalf("expected Track to record 11th sample")
	}
}

func TestRedactingLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := NewRedactingLogger(&buf, WithLogLevel(slog.LevelInfo), WithSensitiveKeys("utr"))

	logger.Info("login attempt",
		slog.String("user_id", "u123"),
		slog.String("password", "secret123"),
		slog.String("api_key", "sk_live_abc"),
		slog.String("header", "Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig"),
		slog.String("utr_number", "123456789012"),
	)

	logged := buf.String()
	for _, leaked := range []string{"secret123", "sk_live_abc", "eyJhbGciOiJIUzI1NiJ9", "123456789012"} {
		if strings.Contains(logged, leaked) {
			t.Fatalf("secret %q leaked in log: %s", leaked, logged)
		}
	}
	if !strings.Contains(logged, "u123") || !strings.Contains(logged, RedactedValue) {
		t.Fatalf("expected user_id and [REDACTED] in log: %s", logged)
	}
}

func BenchmarkCounterInc(b *testing.B) {
	c := &Counter{name: "bench"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Inc()
	}
}

func BenchmarkHistogramObserve(b *testing.B) {
	h := NewHistogram("bench_ms", 1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.Observe(12.5)
	}
}
