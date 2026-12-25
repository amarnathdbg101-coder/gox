package cronx

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

// JobStats har scheduled job ke runtime metrics hold karta hai.
type JobStats struct {
	Name     string
	Runs     int64
	Failures int64
	Skipped  int64
	NextRun  time.Time
	Running  bool
}

// Option Scheduler configuration customize karta hai.
type Option func(*Scheduler)

// WithLogger custom slog.Logger set karta hai.
func WithLogger(l *slog.Logger) Option {
	return func(s *Scheduler) {
		if l != nil {
			s.logger = l
		}
	}
}

// WithLocation cron expressions ke liye timezone set karta hai (default: time.Local).
func WithLocation(loc *time.Location) Option {
	return func(s *Scheduler) {
		if loc != nil {
			s.loc = loc
		}
	}
}

// JobOption individual job behavior customize karta hai.
type JobOption func(*scheduledJob)

// WithAllowConcurrent ek hi job ke multiple overlapping runs allow karta hai (default: skip if running).
func WithAllowConcurrent() JobOption {
	return func(j *scheduledJob) { j.skipIfRunning = false }
}

// WithRetries job fail hone par exponential backoff + jitter retries set karta hai.
func WithRetries(maxRetries int, baseDelay time.Duration) JobOption {
	return func(j *scheduledJob) {
		if maxRetries > 0 {
			j.maxRetries = maxRetries
		}
		if baseDelay > 0 {
			j.retryDelay = baseDelay
		}
	}
}

// WithJobTimeout job execution par max deadline lagata hai (default: no extra timeout).
func WithJobTimeout(d time.Duration) JobOption {
	return func(j *scheduledJob) {
		if d > 0 {
			j.timeout = d
		}
	}
}

// WithRunImmediately Start hote hi job ko turant ek baar chalata hai, phir schedule follow karta hai.
func WithRunImmediately() JobOption {
	return func(j *scheduledJob) { j.runImmediately = true }
}

// Scheduler ek Min-Heap powered background job aur cron scheduler hai.
// N jobs ke liye sirf 1 single timer aur 1 scheduler goroutine use hota hai.
type Scheduler struct {
	logger *slog.Logger
	loc    *time.Location

	mu       sync.Mutex
	jobs     jobHeap
	jobNames map[string]struct{}
	started  bool
	stopped  bool
	wakeupCh chan struct{}

	cancel context.CancelFunc
	loopWg sync.WaitGroup
	jobsWg sync.WaitGroup
}

// New ek naya Scheduler banata hai.
func New(opts ...Option) *Scheduler {
	s := &Scheduler{
		logger:   slog.Default(),
		loc:      time.Local,
		jobNames: make(map[string]struct{}),
		wakeupCh: make(chan struct{}, 1),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	heap.Init(&s.jobs)
	return s
}

// Add ek naya job register karta hai ("@every 5s", "@hourly", ya "*/5 * * * *").
func (s *Scheduler) Add(name, spec string, fn func(context.Context) error, opts ...JobOption) error {
	if name == "" {
		return errors.New("cronx: job name cannot be empty")
	}
	if fn == nil {
		return errors.New("cronx: job callback fn cannot be nil")
	}

	sched, err := ParseSchedule(spec)
	if err != nil {
		return err
	}

	job := &scheduledJob{
		name:          name,
		sched:         sched,
		fn:            fn,
		skipIfRunning: true,
		retryDelay:    100 * time.Millisecond,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(job)
		}
	}

	now := time.Now().In(s.loc)
	if job.runImmediately {
		job.nextRun = now
	} else {
		job.nextRun = sched.Next(now)
	}

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return errors.New("cronx: scheduler is stopped")
	}
	if _, exists := s.jobNames[name]; exists {
		s.mu.Unlock()
		return fmt.Errorf("cronx: duplicate job name %q", name)
	}
	s.jobNames[name] = struct{}{}
	heap.Push(&s.jobs, job)
	started := s.started
	s.mu.Unlock()

	if started {
		s.notify()
	}
	return nil
}

// Remove removes a scheduled job by its name. Returns true if found and removed.
func (s *Scheduler) Remove(name string) bool {
	if name == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	found := false
	newJobs := make(jobHeap, 0, len(s.jobs))
	for _, j := range s.jobs {
		if j.name == name {
			found = true
		} else {
			newJobs = append(newJobs, j)
		}
	}
	if found {
		s.jobs = newJobs
		heap.Init(&s.jobs)
		delete(s.jobNames, name)
		s.notify()
	}
	return found
}

// Trigger immediately dispatches a registered job on-demand.
func (s *Scheduler) Trigger(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("cronx: job name cannot be empty")
	}
	s.mu.Lock()
	var target *scheduledJob
	for _, j := range s.jobs {
		if j.name == name {
			target = j
			break
		}
	}
	s.mu.Unlock()

	if target == nil {
		return fmt.Errorf("cronx: job %q not found", name)
	}
	s.dispatchJob(ctx, target)
	return nil
}

// Start scheduler ko background goroutine me start karta hai.
func (s *Scheduler) Start(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	if s.started || s.stopped {
		s.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.started = true
	s.loopWg.Add(1)
	s.mu.Unlock()

	go s.loop(runCtx)
}

// Stop scheduler loop ko rokta hai aur saare active running jobs ke finish hone ka wait karta hai.
func (s *Scheduler) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	cancel := s.cancel
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		s.loopWg.Wait()
		s.jobsWg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stats saare registered jobs ke metrics return karta hai.
func (s *Scheduler) Stats() []JobStats {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]JobStats, len(s.jobs))
	for i, j := range s.jobs {
		out[i] = JobStats{
			Name:     j.name,
			Runs:     j.runs.Load(),
			Failures: j.failures.Load(),
			Skipped:  j.skipped.Load(),
			NextRun:  j.nextRun,
			Running:  j.running.Load(),
		}
	}
	return out
}

func (s *Scheduler) notify() {
	select {
	case s.wakeupCh <- struct{}{}:
	default:
	}
}

func (s *Scheduler) loop(ctx context.Context) {
	defer s.loopWg.Done()

	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		now := time.Now().In(s.loc)

		s.mu.Lock()
		for len(s.jobs) > 0 && !s.jobs[0].nextRun.After(now) {
			job := heap.Pop(&s.jobs).(*scheduledJob)
			job.nextRun = job.sched.Next(now)
			if !job.nextRun.IsZero() {
				heap.Push(&s.jobs, job)
			}
			s.dispatchJob(ctx, job)
		}

		var wait time.Duration
		var timerCh <-chan time.Time
		if len(s.jobs) > 0 {
			wait = s.jobs[0].nextRun.Sub(now)
			if wait < 0 {
				wait = 0
			}
			if timer == nil {
				timer = time.NewTimer(wait)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(wait)
			}
			timerCh = timer.C
		}
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-s.wakeupCh:
		case <-timerCh:
		}
	}
}

func (s *Scheduler) dispatchJob(ctx context.Context, job *scheduledJob) {
	if job.skipIfRunning && !job.running.CompareAndSwap(false, true) {
		job.skipped.Add(1)
		s.logger.Warn("cronx: skipping overlapping job run", "job", job.name)
		return
	}

	s.jobsWg.Add(1)
	go func() {
		defer s.jobsWg.Done()
		if job.skipIfRunning {
			defer job.running.Store(false)
		}

		job.runs.Add(1)
		err := s.executeWithRetries(ctx, job)
		if err != nil {
			job.failures.Add(1)
			s.logger.Error("cronx: job failed", "job", job.name, "err", err)
		}
	}()
}

func (s *Scheduler) executeWithRetries(ctx context.Context, job *scheduledJob) error {
	attempts := 1 + job.maxRetries
	var lastErr error

	for i := 0; i < attempts; i++ {
		if i > 0 {
			base := job.retryDelay * time.Duration(1<<(i-1))
			jitter := time.Duration(rand.Int64N(int64(job.retryDelay) + 1))
			t := time.NewTimer(base + jitter)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}

		err := s.runOnceSafe(ctx, job)
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return err
		}
	}
	return lastErr
}

func (s *Scheduler) runOnceSafe(parent context.Context, job *scheduledJob) (err error) {
	ctx := parent
	var cancel context.CancelFunc
	if job.timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, job.timeout)
		defer cancel()
	}

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("cronx: job %q panicked: %v", job.name, r)
		}
	}()

	return job.fn(ctx)
}
