package jobx

import (
	"errors"
	"fmt"
)

var (
	// ErrQueueClosed indicates Enqueue was called after Shutdown started.
	ErrQueueClosed = errors.New("jobx: queue is closed")
	// ErrQueueFull indicates the pending queue reached its configured capacity.
	ErrQueueFull = errors.New("jobx: queue is full")
	// ErrUnknownJobType indicates no handler is registered for the job's Type.
	ErrUnknownJobType = errors.New("jobx: unknown job type")
	// ErrDuplicateJob indicates a job with the same idempotency key is already active or within its dedup TTL.
	ErrDuplicateJob = errors.New("jobx: duplicate idempotency key")
	// ErrInvalidJob indicates the job has an empty Type or invalid configuration.
	ErrInvalidJob = errors.New("jobx: invalid job")
	// ErrDeadLetterNotFound indicates the requested job ID does not exist in the dead-letter queue.
	ErrDeadLetterNotFound = errors.New("jobx: dead letter not found")
)

// PanicError wraps a panic recovered during job execution.
type PanicError struct {
	Value any
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("jobx: handler panicked: %v", e.Value)
}
