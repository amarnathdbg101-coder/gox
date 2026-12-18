# fsmx

Zero-dependency, generic, thread-safe Finite State Machine (FSM) and workflow transition engine for Go (`github.com/amarnathdbg101-coder/gox/fsmx`).

## The Problem

Orders, payments, enrollments, subscriptions, and approvals all follow strict state lifecycles (`created -> paid -> shipped`). Writing these with scattered `if/switch` checks leads to invalid transitions, missing audit trails, and hard-to-maintain spaghetti code.

## How `fsmx` Solves It

- **`O(1)` Declarative Transition Table:** Generic `Builder[State, Event, Data]` ensures only explicitly allowed transitions can happen.
- **Guards & Lifecycle Hooks:** Validate business rules before transitioning (`ErrGuardRejected`) and run `OnExit` / `OnEnter` hooks with automatic rollback on failure.
- **Bounded Audit Trail (`History`):** Tracks every `(From, Event, To, At)` transition.
- **Mermaid Diagram Export (`ToMermaid`):** Generates `stateDiagram-v2` directly from your code.

## Quick Start

```go
builder := fsmx.NewBuilder[string, string, *Order]("created").
    Allow("created", "pay", "paid", func(ctx context.Context, _, _, _ string, o *Order) error {
        if o.Amount <= 0 {
            return errors.New("invalid amount")
        }
        return nil
    }).
    Allow("paid", "ship", "shipped")

machine := builder.Build(order)
nextState, err := machine.Fire(ctx, "pay")
```
