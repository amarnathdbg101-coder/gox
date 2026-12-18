package jobx

import (
	"container/heap"
	"time"
)

// scheduledItem wraps a job for the O(log N) Min-Heap priority/delay queue.
type scheduledItem struct {
	job      *Job
	runAt    time.Time
	priority int
	seq      uint64
	index    int
}

// jobMinHeap orders items by:
// 1. Earliest runAt (so delayed/retry jobs wake up at the exact right time),
// 2. Highest priority (for jobs ready at or before now, or equal runAt),
// 3. Lowest seq (FIFO tie-breaker).
type jobMinHeap []*scheduledItem

func (h jobMinHeap) Len() int { return len(h) }

func (h jobMinHeap) Less(i, j int) bool {
	a, b := h[i], h[j]
	if !a.runAt.Equal(b.runAt) {
		return a.runAt.Before(b.runAt)
	}
	if a.priority != b.priority {
		return a.priority > b.priority
	}
	return a.seq < b.seq
}

func (h jobMinHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *jobMinHeap) Push(x any) {
	item := x.(*scheduledItem)
	item.index = len(*h)
	*h = append(*h, item)
}

func (h *jobMinHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*h = old[:n-1]
	return item
}

func (h *jobMinHeap) Peek() *scheduledItem {
	if len(*h) == 0 {
		return nil
	}
	return (*h)[0]
}

var _ heap.Interface = (*jobMinHeap)(nil)
