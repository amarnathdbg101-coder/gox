package concx

import (
	"context"
	"errors"
	"time"
)

// Semaphore ek bounded O(1) concurrency limiter hai jo context cancellation respect karta hai.
type Semaphore struct {
	ch chan struct{}
}

// NewSemaphore capacity n ka semaphore banata hai.
func NewSemaphore(n int) *Semaphore {
	if n <= 0 {
		n = 1
	}
	return &Semaphore{ch: make(chan struct{}, n)}
}

// Acquire ek slot leta hai; agar slot full ho toh ctx cancel hone tak wait karta hai.
func (s *Semaphore) Acquire(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case s.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TryAcquire non-blocking O(1) check karta hai ki slot turant available hai ya nahi.
func (s *Semaphore) TryAcquire() bool {
	select {
	case s.ch <- struct{}{}:
		return true
	default:
		return false
	}
}

// Release ek slot wapas pool me free karta hai.
func (s *Semaphore) Release() error {
	select {
	case <-s.ch:
		return nil
	default:
		return errors.New("concx: semaphore release without matching acquire")
	}
}

// Batch streaming channel se items ko maxSize ya maxWait timeout (jo pehle ho) ke hisaab se
// batch slices me group karta hai — DB bulk inserts aur high-throughput log pipelines ke liye ideal!
func Batch[T any](ctx context.Context, in <-chan T, maxSize int, maxWait time.Duration) <-chan []T {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxSize <= 0 {
		maxSize = 100
	}
	if maxWait <= 0 {
		maxWait = 100 * time.Millisecond
	}

	out := make(chan []T)
	go func() {
		defer close(out)

		buf := make([]T, 0, maxSize)
		timer := time.NewTimer(maxWait)
		defer timer.Stop()

		flush := func() bool {
			if len(buf) == 0 {
				return true
			}
			select {
			case out <- buf:
				buf = make([]T, 0, maxSize)
				return true
			case <-ctx.Done():
				return false
			}
		}

		for {
			select {
			case <-ctx.Done():
				flush()
				return
			case item, ok := <-in:
				if !ok {
					flush()
					return
				}
				buf = append(buf, item)
				if len(buf) >= maxSize {
					if !flush() {
						return
					}
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					timer.Reset(maxWait)
				}
			case <-timer.C:
				if !flush() {
					return
				}
				timer.Reset(maxWait)
			}
		}
	}()
	return out
}
