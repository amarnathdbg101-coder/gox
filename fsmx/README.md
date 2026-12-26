# `fsmx` — Generic Thread-Safe Finite State Machine & Workflow Engine

A zero-dependency, generic, thread-safe Finite State Machine (FSM) and workflow transition engine for Go (`github.com/amarnathdbg101-coder/gox/fsmx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Declarative Transition Table & Guards (`Builder`, `Allow`)
```go
type Order struct {
	ID     string
	Amount float64
}

// 1. Define state machine builder with initial state "created"
builder := fsmx.NewBuilder[string, string, *Order]("created").
	Allow("created", "pay", "paid", func(ctx context.Context, from, event, to string, o *Order) error {
		if o.Amount <= 0 {
			return errors.New("order amount must be greater than zero")
		}
		return nil
	}).
	Allow("paid", "ship", "shipped").
	Allow("shipped", "deliver", "delivered")

// 2. Build machine instance wrapping order entity
machine := builder.Build(order)
```

### 2. Transition Firing & Execution (`Fire`)
```go
// Fire transition event
nextState, err := machine.Fire(ctx, "pay")
if err != nil {
	// Handles fsmx.ErrInvalidTransition or fsmx.ErrGuardRejected
}

fmt.Printf("Current Order State: %s\n", machine.Current())
```

### 3. Transition History & Mermaid Diagram Export (`History`, `ToMermaid`)
```go
// Retrieve full transition audit trail
history := machine.History()
for _, h := range history {
	fmt.Printf("[%s] %s --(%s)--> %s\n", h.Timestamp.Format(time.RFC3339), h.From, h.Event, h.To)
}

// Generate stateDiagram-v2 directly for documentation & UI rendering
mermaidDiagram := builder.ToMermaid()
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `fsmx.NewBuilder[State, Event, Data](initial)` | Creates FSM builder for generic State, Event, and Data types |
| `Builder.Allow(from, event, to, guards...)` | Defines allowed transition rule with optional guard callbacks |
| `Builder.OnEnter(state, hook)` | Registers hook function called after entering state |
| `Builder.OnExit(state, hook)` | Registers hook function called before exiting state |
| `Builder.Build(data)` | Constructs thread-safe `Machine` instance wrapping data |
| `Builder.ToMermaid()` | Exports FSM transition graph as Mermaid `stateDiagram-v2` |
| `Machine.Fire(ctx, event)` | Executes transition event returning `(newState, error)` |
| `Machine.Current()` | Returns current state |
| `Machine.CanFire(event)` | Reports whether event is allowed from current state |
| `Machine.History()` | Returns slice of all past transition records `[]TransitionRecord` |
| `fsmx.ErrInvalidTransition` | Error returned when event is not allowed from current state |
| `fsmx.ErrGuardRejected` | Error returned when guard condition validation fails |
