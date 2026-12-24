package jobx

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJobxPriorityOrder(t *testing.T) {
	q := NewQueue(WithWorkers(1))
	var order []string
	var mu sync.Mutex
	done := make(chan struct{})

	q.Register("task", func(_ context.Context, j Job) error {
		mu.Lock()
		order = append(order, j.Payload.(string))
		if len(order) == 3 {
			close(done)
		}
		mu.Unlock()
		return nil
	})

	_, _ = q.Enqueue(Job{Type: "task", Payload: "low", Priority: 1})
	_, _ = q.Enqueue(Job{Type: "task", Payload: "high", Priority: 10})
	_, _ = q.Enqueue(Job{Type: "task", Payload: "mid", Priority: 5})

	q.Start()
	defer func() { _ = q.Shutdown(context.Background()) }()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for priority jobs")
	}

	if order[0] != "high" || order[1] != "mid" || order[2] != "low" {
		t.Fatalf("unexpected priority order: %v", order)
	}
}

func TestEnqueueFuncBatchCancelEvery(t *testing.T) {
	q := NewQueue(WithWorkers(2))
	q.Register("task", func(_ context.Context, _ Job) error { return nil })

	// 1. EnqueueFunc
	funcRan := make(chan struct{})
	_, err := q.EnqueueFunc(func(ctx context.Context) error {
		close(funcRan)
		return nil
	})
	if err != nil {
		t.Fatalf("EnqueueFunc error = %v", err)
	}

	// 2. EnqueueBatch
	ids, err := q.EnqueueBatch(
		Job{Type: "task"},
		Job{Type: "task"},
	)
	if err != nil || len(ids) != 2 {
		t.Fatalf("EnqueueBatch failed: ids=%v err=%v", ids, err)
	}

	// 3. Cancel
	cancelID, _ := q.Enqueue(Job{Type: "task", Delay: 10 * time.Second})
	if !q.Cancel(cancelID) {
		t.Fatalf("expected pending job %s to be cancelled", cancelID)
	}
	if q.Cancel("non-existent") {
		t.Fatal("expected cancel of non-existent job to return false")
	}

	// Start queue to process EnqueueFunc
	q.Start()
	defer func() { _ = q.Shutdown(context.Background()) }()

	select {
	case <-funcRan:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for EnqueueFunc")
	}

	// 4. Every recurring schedule
	stopEvery := q.Every(20*time.Millisecond, Job{Type: "task"})
	time.Sleep(70 * time.Millisecond)
	stopEvery()

	if q.Stats().Enqueued == 0 {
		t.Fatal("expected recurring jobs to be enqueued")
	}
}

func TestJobxDelayedExecutionAndRetrySuccess(t *testing.T) {
	q := NewQueue(WithWorkers(2), WithBackoff(15*time.Millisecond, 50*time.Millisecond))
	q.Start()
	defer func() { _ = q.Shutdown(context.Background()) }()

	var attempts atomic.Int32
	done := make(chan time.Duration, 1)
	enqueuedAt := time.Now()

	q.Register("email", func(_ context.Context, _ Job) error {
		if attempts.Add(1) < 3 {
			return errors.New("temporary smtp failure")
		}
		done <- time.Since(enqueuedAt)
		return nil
	})

	_, err := q.Enqueue(Job{
		Type:       "email",
		Delay:      25 * time.Millisecond,
		MaxRetries: 3,
	})
	if err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}

	select {
	case elapsed := <-done:
		if elapsed < 25*time.Millisecond {
			t.Fatalf("delayed job ran too early: %v", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retried delayed job")
	}

	stats := q.Stats()
	if stats.Succeeded != 1 || stats.Retried != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestJobxPanicRecoveryDLQAndReplay(t *testing.T) {
	q := NewQueue(
		WithWorkers(1),
		WithBackoff(5*time.Millisecond, 10*time.Millisecond),
		WithDLQCapacity(4),
	)
	q.Start()
	defer func() { _ = q.Shutdown(context.Background()) }()

	var shouldPanic atomic.Bool
	shouldPanic.Store(true)
	recoveredDone := make(chan struct{})

	q.Register("pdf", func(_ context.Context, _ Job) error {
		if shouldPanic.Load() {
			panic("boom")
		}
		close(recoveredDone)
		return nil
	})

	id, err := q.Enqueue(Job{Type: "pdf", MaxRetries: 1})
	if err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(q.DeadLetters()) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	dlq := q.DeadLetters()
	if len(dlq) != 1 || dlq[0].Job.ID != id {
		t.Fatalf("expected job %s in DLQ, got %+v", id, dlq)
	}

	shouldPanic.Store(false)
	if err := q.ReplayDLQ(id); err != nil {
		t.Fatalf("ReplayDLQ() error = %v", err)
	}

	select {
	case <-recoveredDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for replayed job")
	}

	if len(q.DeadLetters()) != 0 {
		t.Fatalf("expected empty DLQ after replay, got %d", len(q.DeadLetters()))
	}
}

func TestJobxIdempotencyCapacityAndClose(t *testing.T) {
	q := NewQueue(WithWorkers(1), WithQueueCapacity(2))
	q.Register("sync", func(_ context.Context, _ Job) error { return nil })

	if _, err := q.Enqueue(Job{Type: "sync", IdempotencyKey: "k1", IdempotencyTTL: 40 * time.Millisecond}); err != nil {
		t.Fatalf("first enqueue error = %v", err)
	}
	if _, err := q.Enqueue(Job{Type: "sync", IdempotencyKey: "k1"}); !errors.Is(err, ErrDuplicateJob) {
		t.Fatalf("expected ErrDuplicateJob, got %v", err)
	}

	if _, err := q.Enqueue(Job{Type: "sync"}); err != nil {
		t.Fatalf("second enqueue error = %v", err)
	}
	if _, err := q.Enqueue(Job{Type: "sync"}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("expected ErrQueueFull, got %v", err)
	}

	if err := q.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if _, err := q.Enqueue(Job{Type: "sync"}); !errors.Is(err, ErrQueueClosed) {
		t.Fatalf("expected ErrQueueClosed, got %v", err)
	}
}

func BenchmarkJobxEnqueueAndProcess(b *testing.B) {
	q := NewQueue(WithWorkers(4), WithQueueCapacity(b.N+100))
	var done atomic.Int64
	ch := make(chan struct{})
	q.Register("noop", func(_ context.Context, _ Job) error {
		if done.Add(1) == int64(b.N) {
			close(ch)
		}
		return nil
	})
	q.Start()
	defer func() { _ = q.Shutdown(context.Background()) }()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = q.Enqueue(Job{Type: "noop"})
	}
	<-ch
}
