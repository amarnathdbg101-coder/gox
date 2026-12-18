package fsmx

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type orderState string
type orderEvent string

const (
	StateCreated  orderState = "created"
	StatePaid     orderState = "paid"
	StateShipped  orderState = "shipped"
	StateRefunded orderState = "refunded"

	EvPay    orderEvent = "pay"
	EvShip   orderEvent = "ship"
	EvRefund orderEvent = "refund"
)

type orderData struct {
	amount int
	logs   []string
}

func TestFSMTransitionsGuardsHooksAndMermaid(t *testing.T) {
	builder := NewBuilder[orderState, orderEvent, *orderData](StateCreated).
		Allow(StateCreated, EvPay, StatePaid, func(_ context.Context, _ orderState, _ orderEvent, _ orderState, d *orderData) error {
			if d.amount <= 0 {
				return errors.New("amount must be positive")
			}
			return nil
		}).
		Allow(StatePaid, EvShip, StateShipped).
		Allow(StatePaid, EvRefund, StateRefunded).
		OnEnter(StatePaid, func(_ context.Context, _ orderState, _ orderEvent, _ orderState, d *orderData) error {
			d.logs = append(d.logs, "entered_paid")
			return nil
		})

	// 1. Guard rejection
	badOrder := builder.Build(&orderData{amount: 0})
	if _, err := badOrder.Fire(context.Background(), EvPay); !errors.Is(err, ErrGuardRejected) {
		t.Fatalf("expected ErrGuardRejected, got %v", err)
	}
	if badOrder.State() != StateCreated {
		t.Fatalf("expected state to stay %s", StateCreated)
	}

	// 2. Valid transitions + invalid transition
	goodOrder := builder.Build(&orderData{amount: 500})
	if !goodOrder.Can(EvPay) || goodOrder.Can(EvShip) {
		t.Fatal("unexpected Can() result")
	}
	if st, err := goodOrder.Fire(context.Background(), EvPay); err != nil || st != StatePaid {
		t.Fatalf("Fire(EvPay) = %s, err=%v", st, err)
	}
	if _, err := goodOrder.Fire(context.Background(), EvShip); err != nil {
		t.Fatalf("Fire(EvShip) = %v", err)
	}
	if _, err := goodOrder.Fire(context.Background(), EvRefund); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition from shipped->refund, got %v", err)
	}

	hist := goodOrder.History()
	if len(hist) != 2 || hist[0].To != StatePaid || hist[1].To != StateShipped {
		t.Fatalf("unexpected history: %+v", hist)
	}

	mermaid := goodOrder.ToMermaid()
	if !strings.Contains(mermaid, "stateDiagram-v2") || !strings.Contains(mermaid, "created --> paid : pay") {
		t.Fatalf("unexpected mermaid output:\n%s", mermaid)
	}
}

func BenchmarkFSMFire(b *testing.B) {
	builder := NewBuilder[int, int, struct{}](0).
		Allow(0, 1, 1).
		Allow(1, 0, 0).
		WithHistoryLimit(0)
	m := builder.Build(struct{}{})
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = m.Fire(ctx, (i+1)&1)
	}
}
