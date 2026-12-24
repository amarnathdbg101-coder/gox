package resilx

import (
	"context"
	"sync"
	"time"
)

// State represents the current CircuitBreaker state.
type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// CircuitBreaker protects downstream dependencies using a fixed-size O(1) ring buffer
// sliding window to track recent success/failure outcomes.
type CircuitBreaker struct {
	mu               sync.Mutex
	state            State
	window           []bool // true = failure, false = success
	windowPos        int
	windowCount      int
	failureCount     int
	failureThreshold float64
	minSamples       int
	openTimeout      time.Duration
	openedAt         time.Time
	halfOpenMaxCalls int
	halfOpenInFlight int
	halfOpenSuccess  int
	onStateChange    func(from, to State)
	isFailure        func(error) bool
	nowFn            func() time.Time
}

// BreakerOption configures a CircuitBreaker.
type BreakerOption func(*CircuitBreaker)

// WithWindowSize sets the sliding window ring buffer size (default 20).
func WithWindowSize(n int) BreakerOption {
	return func(cb *CircuitBreaker) {
		if n > 0 {
			cb.window = make([]bool, n)
		}
	}
}

// WithFailureThreshold sets the failure ratio [0.01, 1.0] and minimum samples required before tripping (default 0.5, 10).
func WithFailureThreshold(ratio float64, minSamples int) BreakerOption {
	return func(cb *CircuitBreaker) {
		if ratio > 0 && ratio <= 1.0 {
			cb.failureThreshold = ratio
		}
		if minSamples > 0 {
			cb.minSamples = minSamples
		}
	}
}

// WithOpenTimeout sets how long the breaker stays open before transitioning to half-open (default 15s).
func WithOpenTimeout(d time.Duration) BreakerOption {
	return func(cb *CircuitBreaker) {
		if d > 0 {
			cb.openTimeout = d
		}
	}
}

// WithHalfOpenMaxCalls sets how many probe calls must succeed in half-open before closing (default 3).
func WithHalfOpenMaxCalls(n int) BreakerOption {
	return func(cb *CircuitBreaker) {
		if n > 0 {
			cb.halfOpenMaxCalls = n
		}
	}
}

// WithOnStateChange registers a callback invoked when the circuit transitions between states.
func WithOnStateChange(fn func(from, to State)) BreakerOption {
	return func(cb *CircuitBreaker) {
		cb.onStateChange = fn
	}
}

// WithFailurePredicate customizes which errors count as circuit failures (default: any non-nil error except context.Canceled).
func WithFailurePredicate(fn func(error) bool) BreakerOption {
	return func(cb *CircuitBreaker) {
		cb.isFailure = fn
	}
}

// NewCircuitBreaker constructs a sliding-window CircuitBreaker.
func NewCircuitBreaker(opts ...BreakerOption) *CircuitBreaker {
	cb := &CircuitBreaker{
		state:            StateClosed,
		window:           make([]bool, 20),
		failureThreshold: 0.5,
		minSamples:       10,
		openTimeout:      15 * time.Second,
		halfOpenMaxCalls: 3,
		nowFn:            time.Now,
		isFailure: func(err error) bool {
			return err != nil && err != context.Canceled
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cb)
		}
	}
	return cb
}

// State returns the current breaker state (updating Open -> HalfOpen if openTimeout elapsed).
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	fn, from, to := cb.maybeTransitionToHalfOpen(cb.nowFn())
	st := cb.state
	cb.mu.Unlock()
	if fn != nil {
		fn(from, to)
	}
	return st
}

// Reset manually resets the circuit breaker to Closed state and clears the error window.
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	fn, from, to := cb.setState(StateClosed)
	cb.resetWindow()
	cb.mu.Unlock()
	if fn != nil {
		fn(from, to)
	}
}

// Execute runs fn guarded by the circuit breaker.
func Execute[T any](ctx context.Context, cb *CircuitBreaker, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if cb == nil {
		return fn(ctx)
	}
	if err := cb.beforeCall(); err != nil {
		return zero, err
	}

	res, err := fn(ctx)
	cb.afterCall(err)
	return res, err
}

// Do is a shorthand alias for Execute.
func Do[T any](ctx context.Context, cb *CircuitBreaker, fn func(context.Context) (T, error)) (T, error) {
	return Execute(ctx, cb, fn)
}

func (cb *CircuitBreaker) beforeCall() error {
	cb.mu.Lock()
	fn, from, to := cb.maybeTransitionToHalfOpen(cb.nowFn())

	var err error
	switch cb.state {
	case StateClosed:
	case StateOpen:
		err = ErrCircuitOpen
	case StateHalfOpen:
		if cb.halfOpenInFlight >= cb.halfOpenMaxCalls {
			err = ErrCircuitOpen
		} else {
			cb.halfOpenInFlight++
		}
	}
	cb.mu.Unlock()

	if fn != nil {
		fn(from, to)
	}
	return err
}

func (cb *CircuitBreaker) afterCall(err error) {
	cb.mu.Lock()
	failed := cb.isFailure(err)

	var fn func(State, State)
	var from, to State

	switch cb.state {
	case StateClosed:
		cb.recordOutcome(failed)
		if cb.windowCount >= cb.minSamples {
			ratio := float64(cb.failureCount) / float64(cb.windowCount)
			if ratio >= cb.failureThreshold {
				fn, from, to = cb.setState(StateOpen)
			}
		}
	case StateHalfOpen:
		if cb.halfOpenInFlight > 0 {
			cb.halfOpenInFlight--
		}
		if failed {
			fn, from, to = cb.setState(StateOpen)
		} else {
			cb.halfOpenSuccess++
			if cb.halfOpenSuccess >= cb.halfOpenMaxCalls {
				cb.resetWindow()
				fn, from, to = cb.setState(StateClosed)
			}
		}
	}
	cb.mu.Unlock()

	if fn != nil {
		fn(from, to)
	}
}

func (cb *CircuitBreaker) recordOutcome(failed bool) {
	if cb.windowCount == len(cb.window) {
		if cb.window[cb.windowPos] {
			cb.failureCount--
		}
	} else {
		cb.windowCount++
	}
	cb.window[cb.windowPos] = failed
	if failed {
		cb.failureCount++
	}
	cb.windowPos = (cb.windowPos + 1) % len(cb.window)
}

func (cb *CircuitBreaker) resetWindow() {
	clear(cb.window)
	cb.windowPos = 0
	cb.windowCount = 0
	cb.failureCount = 0
}

func (cb *CircuitBreaker) maybeTransitionToHalfOpen(now time.Time) (func(State, State), State, State) {
	if cb.state == StateOpen && now.Sub(cb.openedAt) >= cb.openTimeout {
		return cb.setState(StateHalfOpen)
	}
	return nil, cb.state, cb.state
}

func (cb *CircuitBreaker) setState(to State) (func(State, State), State, State) {
	from := cb.state
	if from == to {
		return nil, from, to
	}
	cb.state = to
	if to == StateOpen {
		cb.openedAt = cb.nowFn()
		cb.halfOpenInFlight = 0
		cb.halfOpenSuccess = 0
	} else if to == StateHalfOpen {
		cb.halfOpenInFlight = 0
		cb.halfOpenSuccess = 0
	}
	return cb.onStateChange, from, to
}
