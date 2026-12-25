package cronx

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseScheduleAndNext(t *testing.T) {
	base := time.Date(2026, 12, 17, 10, 7, 30, 0, time.UTC) // Thursday

	s1, err := ParseSchedule("*/15 * * * *")
	if err != nil {
		t.Fatalf("ParseSchedule failed: %v", err)
	}
	want1 := time.Date(2026, 12, 17, 10, 15, 0, 0, time.UTC)
	if got := s1.Next(base); !got.Equal(want1) {
		t.Errorf("*/15 Next = %v, want %v", got, want1)
	}

	s2, err := ParseSchedule("@daily")
	if err != nil {
		t.Fatalf("@daily failed: %v", err)
	}
	want2 := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if got := s2.Next(base); !got.Equal(want2) {
		t.Errorf("@daily Next = %v, want %v", got, want2)
	}

	// Sunday as 7
	if _, err := ParseSchedule("0 12 * * 7"); err != nil {
		t.Errorf("expected Sunday=7 to parse, got %v", err)
	}
	// Invalid expressions
	for _, bad := range []string{"", "* * *", "60 * * * *", "@every -5s"} {
		if _, err := ParseSchedule(bad); err == nil {
			t.Errorf("expected error for invalid spec %q", bad)
		}
	}
}

func TestSchedulerOverlapRetriesPanicAndDrain(t *testing.T) {
	silentLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sched := New(WithLogger(silentLogger))

	// 1. Overlap guard test: runs every 15ms, takes 45ms -> must skip overlaps
	var slowRuns atomic.Int32
	if err := sched.Add("slow", "@every 15ms", func(ctx context.Context) error {
		slowRuns.Add(1)
		time.Sleep(45 * time.Millisecond)
		return nil
	}, WithRunImmediately()); err != nil {
		t.Fatal(err)
	}

	// 2. Retries test: fails once, succeeds on retry
	var retryAttempts atomic.Int32
	if err := sched.Add("retry-job", "@every 1h", func(ctx context.Context) error {
		if retryAttempts.Add(1) == 1 {
			return errors.New("transient fail")
		}
		return nil
	}, WithRunImmediately(), WithRetries(2, 5*time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	// 3. Panic test: must recover without crashing
	if err := sched.Add("panic-job", "@every 1h", func(ctx context.Context) error {
		panic("unexpected panic")
	}, WithRunImmediately()); err != nil {
		t.Fatal(err)
	}

	sched.Start(context.Background())
	time.Sleep(90 * time.Millisecond)

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := sched.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	if retryAttempts.Load() != 2 {
		t.Fatalf("expected retry-job to run 2 times (1 fail + 1 retry), got %d", retryAttempts.Load())
	}

	stats := sched.Stats()
	if len(stats) != 3 {
		t.Fatalf("expected 3 jobs in Stats, got %d", len(stats))
	}
	var slowSkipped int64
	for _, st := range stats {
		if st.Name == "slow" {
			slowSkipped = st.Skipped
		}
	}
	if slowSkipped == 0 {
		t.Errorf("expected slow job to have skipped overlapping runs, got Skipped=%d", slowSkipped)
	}
}

func BenchmarkCronNext(b *testing.B) {
	s, _ := ParseSchedule("*/15 9-17 * * 1-5")
	now := time.Date(2026, 12, 17, 10, 7, 0, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = s.Next(now)
	}
}

func TestAuditCronxEdgeCases(t *testing.T) {
	// 1. IST (+05:30) timezone Next()
	ist := time.FixedZone("IST", 5*3600+30*60)
	s, err := ParseSchedule("30 14 * * *")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 17, 14, 15, 0, 0, ist)
	want := time.Date(2026, 12, 17, 14, 30, 0, 0, ist)
	if got := s.Next(base); !got.Equal(want) {
		t.Fatalf("IST Next = %v, want %v", got, want)
	}

	// 2. Duplicate job name rejected
	sched := New()
	noop := func(ctx context.Context) error { return nil }
	if err := sched.Add("job1", "@every 1m", noop); err != nil {
		t.Fatal(err)
	}
	if err := sched.Add("job1", "@every 2m", noop); err == nil {
		t.Fatal("expected duplicate job name error")
	}
}

func TestSchedulerRemoveAndTrigger(t *testing.T) {
	sched := New()
	var ran atomic.Bool
	noop := func(ctx context.Context) error {
		ran.Store(true)
		return nil
	}

	if err := sched.Add("job-x", "@every 1h", noop); err != nil {
		t.Fatal(err)
	}

	if err := sched.Trigger(context.Background(), "job-x"); err != nil {
		t.Fatalf("Trigger failed: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if !ran.Load() {
		t.Fatal("expected triggered job to have run")
	}

	if !sched.Remove("job-x") {
		t.Fatal("expected Remove to return true for existing job")
	}
	if sched.Remove("non-existent") {
		t.Fatal("expected Remove to return false for non-existent job")
	}
	if err := sched.Trigger(context.Background(), "job-x"); err == nil {
		t.Fatal("expected error when triggering removed job")
	}
}
