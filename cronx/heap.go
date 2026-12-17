package cronx

import (
	"context"
	"sync/atomic"
	"time"
)

type scheduledJob struct {
	name           string
	sched          Schedule
	fn             func(context.Context) error
	nextRun        time.Time
	index          int
	skipIfRunning  bool
	runImmediately bool
	maxRetries     int
	retryDelay     time.Duration
	timeout        time.Duration

	running  atomic.Bool
	runs     atomic.Int64
	failures atomic.Int64
	skipped  atomic.Int64
}

// jobHeap container/heap.Interface implement karta hai (Min-Heap ordered by nextRun).
// DSA/DAA: O(log N) Push/Pop — N jobs ke liye sirf 1 single timer aur 1 scheduler goroutine!
type jobHeap []*scheduledJob

func (h jobHeap) Len() int           { return len(h) }
func (h jobHeap) Less(i, j int) bool { return h[i].nextRun.Before(h[j].nextRun) }
func (h jobHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *jobHeap) Push(x any) {
	item := x.(*scheduledJob)
	item.index = len(*h)
	*h = append(*h, item)
}

func (h *jobHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*h = old[:n-1]
	return item
}
