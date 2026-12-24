package eventx

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
)

// Event represents a published domain event.
type Event struct {
	Topic   string
	Payload any
}

// Handler processes a single Event.
type Handler func(ctx context.Context, ev Event) error

type subscription struct {
	id      uint64
	pattern string
	isWild  bool
	prefix  string
	fn      Handler
}

type asyncTask struct {
	ctx context.Context
	ev  Event
	sub *subscription
}

// Bus is a thread-safe in-process event bus supporting exact topics ("user.created"),
// prefix wildcards ("user.*", "*"), O(1) unsubscribe, panic recovery, and bounded async dispatch.
type Bus struct {
	mu           sync.RWMutex
	closed       bool
	nextSubID    atomic.Uint64
	exactSubs    map[string][]*subscription
	wildcardSubs []*subscription
	subIndex     map[uint64]*subscription

	asyncCh      chan asyncTask
	asyncWorkers int
	asyncOnce    sync.Once
	wg           sync.WaitGroup
	onAsyncErr   func(ev Event, err error)
}

// BusOption configures a Bus.
type BusOption func(*Bus)

// WithAsyncWorkers sets the bounded worker pool size for PublishAsync (default 4).
func WithAsyncWorkers(n int) BusOption {
	return func(b *Bus) {
		if n > 0 {
			b.asyncWorkers = n
		}
	}
}

// WithAsyncQueueSize sets the buffered channel size for PublishAsync (default 1024).
func WithAsyncQueueSize(n int) BusOption {
	return func(b *Bus) {
		if n > 0 {
			b.asyncCh = make(chan asyncTask, n)
		}
	}
}

// WithAsyncErrorHandler registers a callback for errors returned by async handlers.
func WithAsyncErrorHandler(fn func(ev Event, err error)) BusOption {
	return func(b *Bus) {
		b.onAsyncErr = fn
	}
}

// NewBus creates a new in-process event Bus.
func NewBus(opts ...BusOption) *Bus {
	b := &Bus{
		exactSubs:    make(map[string][]*subscription),
		subIndex:     make(map[uint64]*subscription),
		asyncWorkers: 4,
		asyncCh:      make(chan asyncTask, 1024),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	return b
}

// Subscribe registers a handler for an exact topic ("order.paid") or wildcard ("order.*", "*").
func (b *Bus) Subscribe(pattern string, fn Handler) (uint64, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return 0, ErrInvalidTopic
	}
	if fn == nil {
		return 0, ErrNilHandler
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, ErrBusClosed
	}

	id := b.nextSubID.Add(1)
	sub := &subscription{
		id:      id,
		pattern: pattern,
		fn:      fn,
	}
	if pattern == "*" {
		sub.isWild = true
		sub.prefix = ""
		b.wildcardSubs = append(b.wildcardSubs, sub)
	} else if strings.HasSuffix(pattern, ".*") {
		sub.isWild = true
		sub.prefix = strings.TrimSuffix(pattern, "*") // keeps trailing "."
		b.wildcardSubs = append(b.wildcardSubs, sub)
	} else {
		b.exactSubs[pattern] = append(b.exactSubs[pattern], sub)
	}
	b.subIndex[id] = sub
	return id, nil
}

// Once registers a handler that executes once on the next matching event and then automatically unsubscribes.
func (b *Bus) Once(pattern string, fn Handler) (uint64, error) {
	if fn == nil {
		return 0, ErrNilHandler
	}
	var subID uint64
	var once sync.Once

	wrapper := func(ctx context.Context, ev Event) error {
		var err error
		once.Do(func() {
			b.Unsubscribe(subID)
			err = fn(ctx, ev)
		})
		return err
	}

	id, err := b.Subscribe(pattern, wrapper)
	if err != nil {
		return 0, err
	}
	subID = id
	return id, nil
}

// SubscribeMulti registers a handler across multiple topic patterns.
func (b *Bus) SubscribeMulti(patterns []string, fn Handler) ([]uint64, error) {
	if len(patterns) == 0 {
		return nil, ErrInvalidTopic
	}
	ids := make([]uint64, 0, len(patterns))
	for _, p := range patterns {
		id, err := b.Subscribe(p, fn)
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// Unsubscribe removes a subscription by ID in O(1) index lookup.
func (b *Bus) Unsubscribe(subID uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub, ok := b.subIndex[subID]
	if !ok {
		return false
	}
	delete(b.subIndex, subID)

	if sub.isWild {
		b.wildcardSubs = removeSub(b.wildcardSubs, subID)
	} else {
		list := removeSub(b.exactSubs[sub.pattern], subID)
		if len(list) == 0 {
			delete(b.exactSubs, sub.pattern)
		} else {
			b.exactSubs[sub.pattern] = list
		}
	}
	return true
}

// Publish dispatches the event synchronously to all matching subscribers and joins any errors.
func (b *Bus) Publish(ctx context.Context, topic string, payload any) error {
	if topic == "" {
		return ErrInvalidTopic
	}
	subs, closed := b.matchSubscribers(topic)
	if closed {
		return ErrBusClosed
	}
	if len(subs) == 0 {
		return nil
	}

	ev := Event{Topic: topic, Payload: payload}
	var errs []error
	for _, sub := range subs {
		if err := callHandlerSafe(ctx, sub.fn, ev); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// PublishAsync dispatches the event to matching subscribers via a bounded worker pool.
func (b *Bus) PublishAsync(ctx context.Context, topic string, payload any) error {
	if topic == "" {
		return ErrInvalidTopic
	}
	b.ensureAsyncWorkers()

	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return ErrBusClosed
	}

	subs := b.matchSubscribersLocked(topic)
	if len(subs) == 0 {
		return nil
	}

	ev := Event{Topic: topic, Payload: payload}
	for _, sub := range subs {
		select {
		case b.asyncCh <- asyncTask{ctx: ctx, ev: ev, sub: sub}:
		default:
			return ErrQueueFull
		}
	}
	return nil
}

// PublishBatch publishes multiple events in order and joins any handler errors.
func (b *Bus) PublishBatch(ctx context.Context, events ...Event) error {
	var errs []error
	for _, ev := range events {
		if err := b.Publish(ctx, ev.Topic, ev.Payload); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close stops accepting new events and waits for in-flight async handlers to drain.
func (b *Bus) Close(ctx context.Context) error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	close(b.asyncCh)
	b.mu.Unlock()

	done := make(chan struct{})
	go func() {
		b.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Bus) matchSubscribers(topic string) ([]*subscription, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return nil, true
	}
	return b.matchSubscribersLocked(topic), false
}

func (b *Bus) matchSubscribersLocked(topic string) []*subscription {
	exact := b.exactSubs[topic]
	var matched []*subscription
	if len(exact) > 0 {
		matched = make([]*subscription, 0, len(exact)+len(b.wildcardSubs))
		matched = append(matched, exact...)
	}
	for _, sub := range b.wildcardSubs {
		if sub.prefix == "" || strings.HasPrefix(topic, sub.prefix) {
			matched = append(matched, sub)
		}
	}
	return matched
}

func (b *Bus) ensureAsyncWorkers() {
	b.asyncOnce.Do(func() {
		for i := 0; i < b.asyncWorkers; i++ {
			b.wg.Add(1)
			go func() {
				defer b.wg.Done()
				for task := range b.asyncCh {
					if err := callHandlerSafe(task.ctx, task.sub.fn, task.ev); err != nil && b.onAsyncErr != nil {
						b.onAsyncErr(task.ev, err)
					}
				}
			}()
		}
	})
}

func callHandlerSafe(ctx context.Context, fn Handler, ev Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &PanicError{Topic: ev.Topic, Value: r}
		}
	}()
	return fn(ctx, ev)
}

func removeSub(subs []*subscription, id uint64) []*subscription {
	for i, s := range subs {
		if s.id == id {
			copy(subs[i:], subs[i+1:])
			subs[len(subs)-1] = nil
			return subs[:len(subs)-1]
		}
	}
	return subs
}
