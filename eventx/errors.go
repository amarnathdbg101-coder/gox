package eventx

import (
	"errors"
	"fmt"
)

var (
	// ErrBusClosed indicates Publish or Subscribe was called after Bus.Close.
	ErrBusClosed = errors.New("eventx: event bus is closed")
	// ErrInvalidTopic indicates an empty or malformed event topic.
	ErrInvalidTopic = errors.New("eventx: invalid topic")
	// ErrNilHandler indicates a nil handler function was passed to Subscribe.
	ErrNilHandler = errors.New("eventx: nil handler")
	// ErrQueueFull indicates the async event buffer is full.
	ErrQueueFull = errors.New("eventx: async event queue is full")
	// ErrMalformedSignatureHeader indicates the webhook signature header is missing t= or v1=.
	ErrMalformedSignatureHeader = errors.New("eventx: malformed webhook signature header")
	// ErrSignatureExpired indicates the webhook timestamp is outside the allowed replay tolerance.
	ErrSignatureExpired = errors.New("eventx: webhook signature timestamp expired")
	// ErrInvalidSignature indicates HMAC-SHA256 webhook signature verification failed.
	ErrInvalidSignature = errors.New("eventx: invalid webhook signature")
	// ErrEmptySecret indicates an empty webhook signing secret.
	ErrEmptySecret = errors.New("eventx: empty webhook secret")
)

// PanicError wraps a panic recovered inside an event handler.
type PanicError struct {
	Topic string
	Value any
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("eventx: handler for %q panicked: %v", e.Topic, e.Value)
}
