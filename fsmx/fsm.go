package fsmx

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// ErrInvalidTransition indicates no transition is defined from the current state for the given event.
	ErrInvalidTransition = errors.New("fsmx: invalid state transition")
	// ErrGuardRejected indicates a transition guard rejected the state change.
	ErrGuardRejected = errors.New("fsmx: transition rejected by guard")
)

// Guard validates whether a transition is permitted given the current context and domain data.
type Guard[S comparable, E comparable, D any] func(ctx context.Context, from S, event E, to S, data D) error

// Hook runs side-effects when entering or exiting a state.
type Hook[S comparable, E comparable, D any] func(ctx context.Context, from S, event E, to S, data D) error

// TransitionRecord records a completed state transition for auditing.
type TransitionRecord[S comparable, E comparable] struct {
	From  S
	Event E
	To    S
	At    time.Time
}

type transitionRule[S comparable, E comparable, D any] struct {
	to     S
	guards []Guard[S, E, D]
}

// Builder defines states, transitions, guards, and hooks before instantiating a Machine.
type Builder[S comparable, E comparable, D any] struct {
	initial      S
	transitions  map[S]map[E]transitionRule[S, E, D]
	onEnter      map[S][]Hook[S, E, D]
	onExit       map[S][]Hook[S, E, D]
	historyLimit int
}

// NewBuilder creates a new state machine Builder starting at initial state.
func NewBuilder[S comparable, E comparable, D any](initial S) *Builder[S, E, D] {
	return &Builder[S, E, D]{
		initial:      initial,
		transitions:  make(map[S]map[E]transitionRule[S, E, D]),
		onEnter:      make(map[S][]Hook[S, E, D]),
		onExit:       make(map[S][]Hook[S, E, D]),
		historyLimit: 64,
	}
}

// Allow registers a valid O(1) transition from -> to on event, with optional guards.
func (b *Builder[S, E, D]) Allow(from S, event E, to S, guards ...Guard[S, E, D]) *Builder[S, E, D] {
	edges, ok := b.transitions[from]
	if !ok {
		edges = make(map[E]transitionRule[S, E, D])
		b.transitions[from] = edges
	}
	edges[event] = transitionRule[S, E, D]{to: to, guards: guards}
	return b
}

// OnEnter registers a hook invoked after entering state.
func (b *Builder[S, E, D]) OnEnter(state S, fn Hook[S, E, D]) *Builder[S, E, D] {
	if fn != nil {
		b.onEnter[state] = append(b.onEnter[state], fn)
	}
	return b
}

// OnExit registers a hook invoked before leaving state.
func (b *Builder[S, E, D]) OnExit(state S, fn Hook[S, E, D]) *Builder[S, E, D] {
	if fn != nil {
		b.onExit[state] = append(b.onExit[state], fn)
	}
	return b
}

// WithHistoryLimit caps the audit trail length (default 64; 0 disables history).
func (b *Builder[S, E, D]) WithHistoryLimit(n int) *Builder[S, E, D] {
	if n >= 0 {
		b.historyLimit = n
	}
	return b
}

// Build creates a thread-safe Machine instance bound to data.
func (b *Builder[S, E, D]) Build(data D) *Machine[S, E, D] {
	return &Machine[S, E, D]{
		state:        b.initial,
		data:         data,
		transitions:  b.transitions,
		onEnter:      b.onEnter,
		onExit:       b.onExit,
		historyLimit: b.historyLimit,
	}
}

// Machine is a thread-safe, typed Finite State Machine with O(1) transitions and audit history.
type Machine[S comparable, E comparable, D any] struct {
	mu           sync.Mutex
	state        S
	data         D
	transitions  map[S]map[E]transitionRule[S, E, D]
	onEnter      map[S][]Hook[S, E, D]
	onExit       map[S][]Hook[S, E, D]
	history      []TransitionRecord[S, E]
	historyLimit int
}

// State returns the current state.
func (m *Machine[S, E, D]) State() S {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Can reports whether event is a valid transition from the current state (without running guards).
func (m *Machine[S, E, D]) Can(event E) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	edges := m.transitions[m.state]
	_, ok := edges[event]
	return ok
}

// Fire executes an event transition, validating guards and running exit/enter hooks atomically.
func (m *Machine[S, E, D]) Fire(ctx context.Context, event E) (S, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	from := m.state
	rule, ok := m.transitions[from][event]
	if !ok {
		return from, fmt.Errorf("%w: cannot fire %v from %v", ErrInvalidTransition, event, from)
	}

	for _, g := range rule.guards {
		if g == nil {
			continue
		}
		if err := g(ctx, from, event, rule.to, m.data); err != nil {
			return from, fmt.Errorf("%w: %v", ErrGuardRejected, err)
		}
	}

	for _, fn := range m.onExit[from] {
		if err := fn(ctx, from, event, rule.to, m.data); err != nil {
			return from, err
		}
	}

	m.state = rule.to

	for _, fn := range m.onEnter[rule.to] {
		if err := fn(ctx, from, event, rule.to, m.data); err != nil {
			m.state = from // roll back on enter hook failure
			return from, err
		}
	}

	if m.historyLimit > 0 {
		if len(m.history) >= m.historyLimit {
			copy(m.history, m.history[1:])
			m.history[len(m.history)-1] = TransitionRecord[S, E]{
				From:  from,
				Event: event,
				To:    rule.to,
				At:    time.Now(),
			}
		} else {
			m.history = append(m.history, TransitionRecord[S, E]{
				From:  from,
				Event: event,
				To:    rule.to,
				At:    time.Now(),
			})
		}
	}

	return m.state, nil
}

// History returns a copy of recorded state transitions.
func (m *Machine[S, E, D]) History() []TransitionRecord[S, E] {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TransitionRecord[S, E], len(m.history))
	copy(out, m.history)
	return out
}

// ToMermaid exports the state transition graph in deterministic Mermaid stateDiagram-v2 format.
func (m *Machine[S, E, D]) ToMermaid() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	lines := make([]string, 0)
	for from, edges := range m.transitions {
		for ev, rule := range edges {
			lines = append(lines, fmt.Sprintf("    %v --> %v : %v\n", from, rule.to, ev))
		}
	}
	slices.Sort(lines)

	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	for _, line := range lines {
		b.WriteString(line)
	}
	return b.String()
}
