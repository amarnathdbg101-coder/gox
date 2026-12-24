package jobx

import (
	"container/heap"
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

// Handler processes a single background job. Returning a non-nil error triggers
// exponential backoff retries up to Job.MaxRetries before moving to the DLQ.
type Handler func(ctx context.Context, job Job) error

// Job describes a unit of background work.
type Job struct {
	ID             string
	Type           string
	Payload        any
	Priority       int
	MaxRetries     int
	Timeout        time.Duration
	Delay          time.Duration
	IdempotencyKey string
	IdempotencyTTL time.Duration
	Attempts       int
}

// DeadLetter records a job that exhausted all retries.
type DeadLetter struct {
	Job      Job
	LastErr  string
	FailedAt time.Time
}

// Stats reports queue counters atomically.
type Stats struct {
	Enqueued     uint64
	Succeeded    uint64
	Retried      uint64
	DeadLettered uint64
	InFlight     int64
	Ready        int
	Delayed      int
	DLQSize      int
}

// readyHeap orders ready jobs strictly by highest Priority first, then FIFO seq.
type readyHeap []*scheduledItem

func (h readyHeap) Len() int { return len(h) }
func (h readyHeap) Less(i, j int) bool {
	if h[i].priority != h[j].priority {
		return h[i].priority > h[j].priority
	}
	return h[i].seq < h[j].seq
}
func (h readyHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *readyHeap) Push(x any) {
	item := x.(*scheduledItem)
	item.index = len(*h)
	*h = append(*h, item)
}
func (h *readyHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*h = old[:n-1]
	return item
}

// Queue is an in-process priority + delayed background job engine with exponential backoff,
// idempotency deduplication, bounded DLQ ring buffer, and graceful shutdown.
type Queue struct {
	workers       int
	capacity      int
	dlqCapacity   int
	baseBackoff   time.Duration
	maxBackoff    time.Duration
	defaultMaxRet int
	defaultTimout time.Duration

	mu       sync.Mutex
	notifyCh chan struct{}
	closed   bool
	started  bool

	ready   readyHeap
	delayed jobMinHeap
	seq     uint64

	handlers map[string]Handler
	idem     map[string]time.Time

	dlq      []DeadLetter
	dlqHead  int
	dlqCount int

	wg       sync.WaitGroup
	stopCtx  context.Context
	stopFunc context.CancelFunc

	enqueued     atomic.Uint64
	succeeded    atomic.Uint64
	retried      atomic.Uint64
	deadLettered atomic.Uint64
	inFlight     atomic.Int64
}

// Option configures a Queue.
type Option func(*Queue)

// WithWorkers sets the number of concurrent worker goroutines (default 4).
func WithWorkers(n int) Option {
	return func(q *Queue) {
		if n > 0 {
			q.workers = n
		}
	}
}

// WithQueueCapacity sets the max total pending (ready + delayed) jobs before Enqueue returns ErrQueueFull (default 4096).
func WithQueueCapacity(n int) Option {
	return func(q *Queue) {
		if n > 0 {
			q.capacity = n
		}
	}
}

// WithDLQCapacity sets the bounded Dead Letter Queue ring buffer size (default 256).
func WithDLQCapacity(n int) Option {
	return func(q *Queue) {
		if n > 0 {
			q.dlqCapacity = n
		}
	}
}

// WithBackoff configures exponential backoff bounds (default 100ms base, 30s max).
func WithBackoff(base, max time.Duration) Option {
	return func(q *Queue) {
		if base > 0 {
			q.baseBackoff = base
		}
		if max > 0 {
			q.maxBackoff = max
		}
	}
}

// WithDefaultRetries sets the default MaxRetries when Job.MaxRetries == 0 (default 3; set -1 on Job for 0 retries).
func WithDefaultRetries(n int) Option {
	return func(q *Queue) {
		if n >= 0 {
			q.defaultMaxRet = n
		}
	}
}

// WithDefaultTimeout sets per-job execution timeout when Job.Timeout == 0 (default 30s).
func WithDefaultTimeout(d time.Duration) Option {
	return func(q *Queue) {
		if d > 0 {
			q.defaultTimout = d
		}
	}
}

// NewQueue constructs a new Queue with production-safe defaults.
func NewQueue(opts ...Option) *Queue {
	stopCtx, stopFunc := context.WithCancel(context.Background())
	q := &Queue{
		workers:       4,
		capacity:      4096,
		dlqCapacity:   256,
		baseBackoff:   100 * time.Millisecond,
		maxBackoff:    30 * time.Second,
		defaultMaxRet: 3,
		defaultTimout: 30 * time.Second,
		notifyCh:      make(chan struct{}, 1),
		handlers:      make(map[string]Handler),
		idem:          make(map[string]time.Time),
		stopCtx:       stopCtx,
		stopFunc:      stopFunc,
	}

	q.handlers["__inline_func__"] = func(ctx context.Context, job Job) error {
		if fn, ok := job.Payload.(func(context.Context) error); ok && fn != nil {
			return fn(ctx)
		}
		return nil
	}

	for _, opt := range opts {
		if opt != nil {
			opt(q)
		}
	}
	q.dlq = make([]DeadLetter, q.dlqCapacity)
	return q
}

// Register binds a Handler to a job Type.
func (q *Queue) Register(jobType string, fn Handler) {
	if jobType == "" || fn == nil {
		return
	}
	q.mu.Lock()
	q.handlers[jobType] = fn
	q.mu.Unlock()
}

// Start launches the scheduler and worker goroutines. Calling Start multiple times is safe.
func (q *Queue) Start() {
	q.mu.Lock()
	if q.started || q.closed {
		q.mu.Unlock()
		return
	}
	q.started = true
	q.mu.Unlock()

	dispatchCh := make(chan *scheduledItem)

	// Scheduler goroutine: promotes due delayed items and feeds workers from readyHeap.
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		defer close(dispatchCh)
		q.schedulerLoop(dispatchCh)
	}()

	for i := 0; i < q.workers; i++ {
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for item := range dispatchCh {
				q.executeItem(item)
			}
		}()
	}
}

// EnqueueFunc enqueues an inline closure function for background execution.
func (q *Queue) EnqueueFunc(fn func(ctx context.Context) error) (string, error) {
	if fn == nil {
		return "", ErrInvalidJob
	}
	return q.Enqueue(Job{
		Type:    "__inline_func__",
		Payload: fn,
	})
}

// Enqueue submits a job for execution.
func (q *Queue) Enqueue(job Job) (string, error) {
	if job.Type == "" {
		return "", ErrInvalidJob
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return "", ErrQueueClosed
	}
	if _, ok := q.handlers[job.Type]; !ok {
		return "", ErrUnknownJobType
	}
	if len(q.ready)+len(q.delayed) >= q.capacity {
		return "", ErrQueueFull
	}

	now := time.Now()
	if job.IdempotencyKey != "" {
		q.pruneExpiredIdempotency(now)
		if exp, exists := q.idem[job.IdempotencyKey]; exists && exp.After(now) {
			return "", ErrDuplicateJob
		}
		ttl := job.IdempotencyTTL
		if ttl <= 0 {
			ttl = 10 * time.Minute
		}
		q.idem[job.IdempotencyKey] = now.Add(ttl)
	}

	q.seq++
	if job.ID == "" {
		job.ID = fmt.Sprintf("job-%d-%d", now.UnixNano(), q.seq)
	}
	if job.MaxRetries == 0 {
		job.MaxRetries = q.defaultMaxRet
	} else if job.MaxRetries < 0 {
		job.MaxRetries = 0
	}
	if job.Timeout <= 0 {
		job.Timeout = q.defaultTimout
	}

	jobCopy := job
	item := &scheduledItem{
		job:      &jobCopy,
		priority: jobCopy.Priority,
		seq:      q.seq,
	}

	if jobCopy.Delay > 0 {
		item.runAt = now.Add(jobCopy.Delay)
		heap.Push(&q.delayed, item)
	} else {
		item.runAt = now
		heap.Push(&q.ready, item)
	}

	q.enqueued.Add(1)
	q.signal()
	return jobCopy.ID, nil
}

// EnqueueBatch submits multiple jobs atomically in a single lock acquisition.
func (q *Queue) EnqueueBatch(jobs ...Job) ([]string, error) {
	if len(jobs) == 0 {
		return nil, nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return nil, ErrQueueClosed
	}
	if len(q.ready)+len(q.delayed)+len(jobs) > q.capacity {
		return nil, ErrQueueFull
	}

	ids := make([]string, 0, len(jobs))
	now := time.Now()

	for i := range jobs {
		job := jobs[i]
		if job.Type == "" {
			return nil, ErrInvalidJob
		}
		if _, ok := q.handlers[job.Type]; !ok {
			return nil, ErrUnknownJobType
		}

		if job.IdempotencyKey != "" {
			q.pruneExpiredIdempotency(now)
			if exp, exists := q.idem[job.IdempotencyKey]; exists && exp.After(now) {
				return nil, ErrDuplicateJob
			}
			ttl := job.IdempotencyTTL
			if ttl <= 0 {
				ttl = 10 * time.Minute
			}
			q.idem[job.IdempotencyKey] = now.Add(ttl)
		}

		q.seq++
		if job.ID == "" {
			job.ID = fmt.Sprintf("job-%d-%d", now.UnixNano(), q.seq)
		}
		if job.MaxRetries == 0 {
			job.MaxRetries = q.defaultMaxRet
		} else if job.MaxRetries < 0 {
			job.MaxRetries = 0
		}
		if job.Timeout <= 0 {
			job.Timeout = q.defaultTimout
		}

		jobCopy := job
		item := &scheduledItem{
			job:      &jobCopy,
			priority: jobCopy.Priority,
			seq:      q.seq,
		}

		if jobCopy.Delay > 0 {
			item.runAt = now.Add(jobCopy.Delay)
			heap.Push(&q.delayed, item)
		} else {
			item.runAt = now
			heap.Push(&q.ready, item)
		}

		ids = append(ids, jobCopy.ID)
		q.enqueued.Add(1)
	}

	q.signal()
	return ids, nil
}

// Cancel removes a pending job from the ready or delayed queue by its ID.
// Returns true if the job was found and removed before execution.
func (q *Queue) Cancel(jobID string) bool {
	if jobID == "" {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, item := range q.ready {
		if item.job.ID == jobID {
			heap.Remove(&q.ready, i)
			return true
		}
	}
	for i, item := range q.delayed {
		if item.job.ID == jobID {
			heap.Remove(&q.delayed, i)
			return true
		}
	}
	return false
}

// Every schedules a job to repeat every interval.
// Returns a cancel function to stop the recurring schedule.
func (q *Queue) Every(interval time.Duration, job Job) func() {
	if interval <= 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(q.stopCtx)

	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				j := job
				j.ID = ""
				_, _ = q.Enqueue(j)
			}
		}
	}()

	return cancel
}

// Shutdown stops accepting new jobs and waits for active workers to finish or ctx to expire.
func (q *Queue) Shutdown(ctx context.Context) error {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		q.signal()
	}
	q.mu.Unlock()

	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		q.stopFunc()
		return nil
	case <-ctx.Done():
		q.stopFunc()
		return ctx.Err()
	}
}

// DeadLetters returns a snapshot of jobs currently in the DLQ ring buffer (oldest to newest).
func (q *Queue) DeadLetters() []DeadLetter {
	q.mu.Lock()
	defer q.mu.Unlock()

	out := make([]DeadLetter, 0, q.dlqCount)
	if q.dlqCount == 0 {
		return out
	}
	start := (q.dlqHead - q.dlqCount + q.dlqCapacity) % q.dlqCapacity
	for i := 0; i < q.dlqCount; i++ {
		idx := (start + i) % q.dlqCapacity
		out = append(out, q.dlq[idx])
	}
	return out
}

// ReplayDLQ re-enqueues a dead-lettered job by ID and removes it from the DLQ.
func (q *Queue) ReplayDLQ(id string) error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return ErrQueueClosed
	}
	start := (q.dlqHead - q.dlqCount + q.dlqCapacity) % q.dlqCapacity
	foundOffset := -1
	var target Job
	for i := 0; i < q.dlqCount; i++ {
		idx := (start + i) % q.dlqCapacity
		if q.dlq[idx].Job.ID == id {
			foundOffset = i
			target = q.dlq[idx].Job
			break
		}
	}
	if foundOffset < 0 {
		q.mu.Unlock()
		return ErrDeadLetterNotFound
	}

	// Shift remaining DLQ entries to preserve order and clear vacated slot for GC.
	for i := foundOffset; i < q.dlqCount-1; i++ {
		cur := (start + i) % q.dlqCapacity
		next := (start + i + 1) % q.dlqCapacity
		q.dlq[cur] = q.dlq[next]
	}
	q.dlqCount--
	vacated := (start + q.dlqCount) % q.dlqCapacity
	q.dlq[vacated] = DeadLetter{}
	q.dlqHead = vacated
	q.mu.Unlock()

	target.Attempts = 0
	target.Delay = 0
	target.IdempotencyKey = ""
	_, err := q.Enqueue(target)
	return err
}

// Stats returns a snapshot of queue metrics.
func (q *Queue) Stats() Stats {
	q.mu.Lock()
	ready := len(q.ready)
	delayed := len(q.delayed)
	dlqSize := q.dlqCount
	q.mu.Unlock()

	return Stats{
		Enqueued:     q.enqueued.Load(),
		Succeeded:    q.succeeded.Load(),
		Retried:      q.retried.Load(),
		DeadLettered: q.deadLettered.Load(),
		InFlight:     q.inFlight.Load(),
		Ready:        ready,
		Delayed:      delayed,
		DLQSize:      dlqSize,
	}
}

func (q *Queue) signal() {
	select {
	case q.notifyCh <- struct{}{}:
	default:
	}
}

func (q *Queue) schedulerLoop(dispatchCh chan<- *scheduledItem) {
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		q.mu.Lock()
		now := time.Now()
		for q.delayed.Len() > 0 && !q.delayed.Peek().runAt.After(now) {
			due := heap.Pop(&q.delayed).(*scheduledItem)
			heap.Push(&q.ready, due)
		}

		if q.ready.Len() > 0 {
			next := heap.Pop(&q.ready).(*scheduledItem)
			q.mu.Unlock()

			// Dispatch even if closed? No: when closed, drain ready items cleanly before exiting.
			dispatchCh <- next
			continue
		}

		if q.closed && q.delayed.Len() == 0 {
			q.mu.Unlock()
			return
		}
		if q.closed && q.inFlight.Load() == 0 && q.ready.Len() == 0 {
			// On shutdown, do not wait indefinitely for future delayed retries.
			q.mu.Unlock()
			return
		}

		var waitCh <-chan time.Time
		if q.delayed.Len() > 0 {
			d := time.Until(q.delayed.Peek().runAt)
			if d < 0 {
				d = 0
			}
			if timer == nil {
				timer = time.NewTimer(d)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(d)
			}
			waitCh = timer.C
		}
		q.mu.Unlock()

		select {
		case <-q.notifyCh:
		case <-waitCh:
		}
	}
}

func (q *Queue) executeItem(item *scheduledItem) {
	q.inFlight.Add(1)
	defer func() {
		if q.inFlight.Add(-1) == 0 {
			q.mu.Lock()
			closed := q.closed
			q.mu.Unlock()
			if closed {
				q.signal()
			}
		}
	}()

	q.mu.Lock()
	handler := q.handlers[item.job.Type]
	q.mu.Unlock()

	if handler == nil {
		q.pushDLQ(*item.job, ErrUnknownJobType)
		return
	}

	item.job.Attempts++
	ctx, cancel := context.WithTimeout(q.stopCtx, item.job.Timeout)
	err := runJobSafely(ctx, handler, *item.job)
	cancel()

	if err == nil {
		q.succeeded.Add(1)
		return
	}

	// Retry if attempts remain and queue is still open.
	if item.job.Attempts <= item.job.MaxRetries {
		delay := q.computeBackoff(item.job.Attempts)
		q.mu.Lock()
		if !q.closed {
			q.seq++
			item.seq = q.seq
			item.runAt = time.Now().Add(delay)
			heap.Push(&q.delayed, item)
			q.retried.Add(1)
			q.signal()
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()
	}

	q.pushDLQ(*item.job, err)
}

func runJobSafely(ctx context.Context, fn Handler, job Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &PanicError{Value: r}
		}
	}()
	return fn(ctx, job)
}

// computeBackoff applies capped exponential backoff with full jitter to avoid thundering herds.
func (q *Queue) computeBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 30 {
		shift = 30
	}
	backoff := q.baseBackoff << shift
	if backoff <= 0 || backoff > q.maxBackoff {
		backoff = q.maxBackoff
	}
	if backoff <= 1 {
		return backoff
	}
	// Full jitter in [backoff/2, backoff]
	half := backoff / 2
	return half + time.Duration(rand.Int64N(int64(backoff-half)+1))
}

func (q *Queue) pushDLQ(job Job, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	msg := ""
	if err != nil {
		msg = err.Error()
	}
	q.dlq[q.dlqHead] = DeadLetter{
		Job:      job,
		LastErr:  msg,
		FailedAt: time.Now(),
	}
	q.dlqHead = (q.dlqHead + 1) % q.dlqCapacity
	if q.dlqCount < q.dlqCapacity {
		q.dlqCount++
	}
	q.deadLettered.Add(1)
}

func (q *Queue) pruneExpiredIdempotency(now time.Time) {
	if len(q.idem) < 256 {
		return
	}
	for k, exp := range q.idem {
		if !exp.After(now) {
			delete(q.idem, k)
		}
	}
}
