package concx

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMapAndForEachOrderAndPanicRecovery(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6, 7, 8}
	got, err := Map(context.Background(), items, 4, func(ctx context.Context, n int) (int, error) {
		return n * n, nil
	})
	if err != nil {
		t.Fatalf("Map failed: %v", err)
	}
	for i, n := range items {
		if got[i] != n*n {
			t.Fatalf("index %d: got %d, want %d", i, got[i], n*n)
		}
	}

	// Single item fast path check
	singleGot, err := Map(context.Background(), []int{9}, 4, func(ctx context.Context, n int) (int, error) {
		return n * n, nil
	})
	if err != nil || len(singleGot) != 1 || singleGot[0] != 81 {
		t.Fatalf("single item Map fast path failed: %v", singleGot)
	}

	// Panic inside worker must NOT crash process, must return *PanicError
	_, err = Map(context.Background(), items, 2, func(ctx context.Context, n int) (int, error) {
		if n == 4 {
			panic("worker boom")
		}
		return n, nil
	})
	var pErr *PanicError
	if !errors.As(err, &pErr) {
		t.Fatalf("expected *PanicError, got %v", err)
	}
}

func TestStreamChannelAndGoSimple(t *testing.T) {
	// 1. Group GoSimple
	g, _ := NewGroup(context.Background())
	ran := false
	g.GoSimple(func() error {
		ran = true
		return nil
	})
	if err := g.Wait(); err != nil || !ran {
		t.Fatalf("GoSimple failed: err=%v ran=%v", err, ran)
	}

	// 2. Stream Channel Worker Pool
	inCh := make(chan int, 5)
	for i := 1; i <= 5; i++ {
		inCh <- i
	}
	close(inCh)

	outCh := Stream(context.Background(), inCh, 2, func(ctx context.Context, n int) (int, error) {
		return n * 10, nil
	})

	var results []int
	for res := range outCh {
		results = append(results, res)
	}
	if len(results) != 5 {
		t.Fatalf("expected 5 results from Stream, got %d", len(results))
	}
}

func TestGroupLimitAndCollectAll(t *testing.T) {
	var active, maxSeen atomic.Int32
	g, _ := NewGroup(context.Background(), WithLimit(2), WithCollectAllErrors())

	for i := 0; i < 6; i++ {
		i := i
		g.Go(func(ctx context.Context) error {
			cur := active.Add(1)
			for {
				prev := maxSeen.Load()
				if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
			if i == 1 || i == 4 {
				return errors.New("fail")
			}
			return nil
		})
	}

	err := g.Wait()
	if err == nil {
		t.Fatal("expected joined errors")
	}
	if maxSeen.Load() > 2 {
		t.Fatalf("WithLimit(2) exceeded: maxSeen=%d", maxSeen.Load())
	}
}

func TestSingleflightDeduplication(t *testing.T) {
	var flight Flight[string, string]
	var calls atomic.Int32

	const workers = 20
	var wg sync.WaitGroup
	results := make([]string, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			val, _, err := flight.Do(context.Background(), "user:42", func(ctx context.Context) (string, error) {
				calls.Add(1)
				time.Sleep(30 * time.Millisecond)
				return "aman", nil
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			results[idx] = val
		}(i)
	}
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("expected Singleflight to execute fn once, ran %d times", calls.Load())
	}
	for i, r := range results {
		if r != "aman" {
			t.Fatalf("worker %d got %q", i, r)
		}
	}
}

func TestSemaphoreAndBatch(t *testing.T) {
	sem := NewSemaphore(1)
	if !sem.TryAcquire() {
		t.Fatal("expected first TryAcquire to succeed")
	}
	if sem.TryAcquire() {
		t.Fatal("expected second TryAcquire to fail when full")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := sem.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if err := sem.Release(); err != nil {
		t.Fatalf("Release failed: %v", err)
	}

	// Batch test: 5 items with maxSize=3 -> should yield [1,2,3] and [4,5]
	in := make(chan int, 5)
	for i := 1; i <= 5; i++ {
		in <- i
	}
	close(in)

	var batches [][]int
	for b := range Batch(context.Background(), in, 3, 50*time.Millisecond) {
		batches = append(batches, b)
	}
	if len(batches) != 2 || len(batches[0]) != 3 || len(batches[1]) != 2 {
		t.Fatalf("unexpected batches: %+v", batches)
	}
}

func TestShutdownLIFOOrder(t *testing.T) {
	sd := NewShutdown()
	var order []string

	sd.Register("db", func(ctx context.Context) error {
		order = append(order, "db")
		return nil
	})
	sd.Register("worker", func(ctx context.Context) error {
		order = append(order, "worker")
		return nil
	})
	sd.Register("http", func(ctx context.Context) error {
		order = append(order, "http")
		return nil
	})

	if err := sd.Run(time.Second); err != nil {
		t.Fatalf("Shutdown.Run failed: %v", err)
	}
	if len(order) != 3 || order[0] != "http" || order[1] != "worker" || order[2] != "db" {
		t.Fatalf("expected LIFO order [http worker db], got %v", order)
	}
}

func BenchmarkMapAtomic(b *testing.B) {
	items := make([]int, 1000)
	for i := range items {
		items[i] = i
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := Map(context.Background(), items, 8, func(_ context.Context, n int) (int, error) {
			return n * 2, nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestAuditConcxEdgeCases(t *testing.T) {
	// 1. Map nil fn guard
	if _, err := Map[int, int](context.Background(), []int{1}, 2, nil); err == nil {
		t.Fatal("expected error for nil fn")
	}

	// 2. Shutdown continues remaining hooks even if one hook panics
	sd := NewShutdown()
	dbClosed := false
	sd.Register("db", func(ctx context.Context) error {
		dbClosed = true
		return nil
	})
	sd.Register("panicky", func(ctx context.Context) error {
		panic("hook crash")
	})
	if err := sd.Run(time.Second); err == nil || !dbClosed {
		t.Fatalf("expected error from panicky hook AND dbClosed=true, got err=%v dbClosed=%v", err, dbClosed)
	}
}

func TestWaitAllAndWorkerPool(t *testing.T) {
	// WaitAll
	var count atomic.Int32
	err := WaitAll(context.Background(),
		func(ctx context.Context) error { count.Add(1); return nil },
		func(ctx context.Context) error { count.Add(1); return nil },
	)
	if err != nil || count.Load() != 2 {
		t.Fatalf("WaitAll failed: err=%v count=%d", err, count.Load())
	}

	// WorkerPool
	wp := NewWorkerPool(context.Background(), 2, 10)
	var processed atomic.Int32
	for i := 0; i < 5; i++ {
		wp.Submit(func(ctx context.Context) error {
			processed.Add(1)
			return nil
		})
	}
	wp.Close()
	if processed.Load() != 5 {
		t.Fatalf("WorkerPool processed=%d, want 5", processed.Load())
	}
}
