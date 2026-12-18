package eventx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestBusExactWildcardUnsubscribeAndPanic(t *testing.T) {
	bus := NewBus()
	defer func() { _ = bus.Close(context.Background()) }()

	var exactCount, wildCount, allCount atomic.Int32
	sub1, err := bus.Subscribe("order.paid", func(_ context.Context, _ Event) error {
		exactCount.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe exact = %v", err)
	}
	_, _ = bus.Subscribe("order.*", func(_ context.Context, _ Event) error {
		wildCount.Add(1)
		return nil
	})
	_, _ = bus.Subscribe("*", func(_ context.Context, _ Event) error {
		allCount.Add(1)
		return nil
	})
	_, _ = bus.Subscribe("order.paid", func(_ context.Context, _ Event) error {
		panic("handler crash")
	})

	err = bus.Publish(context.Background(), "order.paid", map[string]any{"amount": 499})
	var panicErr *PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("expected PanicError in joined errors, got %v", err)
	}
	if exactCount.Load() != 1 || wildCount.Load() != 1 || allCount.Load() != 1 {
		t.Fatalf("counts = %d/%d/%d, want 1/1/1", exactCount.Load(), wildCount.Load(), allCount.Load())
	}

	if !bus.Unsubscribe(sub1) {
		t.Fatal("expected Unsubscribe(sub1) = true")
	}
	_ = bus.Publish(context.Background(), "order.created", nil)
	if exactCount.Load() != 1 || wildCount.Load() != 2 || allCount.Load() != 2 {
		t.Fatalf("after unsubscribe counts = %d/%d/%d, want 1/2/2", exactCount.Load(), wildCount.Load(), allCount.Load())
	}
}

func TestBusAsyncAndDrainOnClose(t *testing.T) {
	var errCount atomic.Int32
	bus := NewBus(
		WithAsyncWorkers(2),
		WithAsyncErrorHandler(func(_ Event, _ error) {
			errCount.Add(1)
		}),
	)

	var handled atomic.Int32
	_, _ = bus.Subscribe("user.signup", func(_ context.Context, _ Event) error {
		time.Sleep(15 * time.Millisecond)
		handled.Add(1)
		return errors.New("async warning")
	})

	for i := 0; i < 4; i++ {
		if err := bus.PublishAsync(context.Background(), "user.signup", i); err != nil {
			t.Fatalf("PublishAsync = %v", err)
		}
	}

	if err := bus.Close(context.Background()); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if handled.Load() != 4 || errCount.Load() != 4 {
		t.Fatalf("handled=%d errCount=%d, want 4/4", handled.Load(), errCount.Load())
	}
	if err := bus.Publish(context.Background(), "user.signup", nil); !errors.Is(err, ErrBusClosed) {
		t.Fatalf("expected ErrBusClosed after Close, got %v", err)
	}
}

func TestWebhookSignVerifyAndDispatcher(t *testing.T) {
	secret := []byte("whsec_super_secret_key_123")
	payload := []byte(`{"event":"payment.captured","amount":999}`)
	now := time.Now()

	sig, err := SignWebhook(secret, payload, now)
	if err != nil {
		t.Fatalf("SignWebhook = %v", err)
	}
	if err := verifyWebhookAt(secret, payload, sig, 5*time.Minute, now.Add(time.Minute)); err != nil {
		t.Fatalf("verifyWebhookAt(valid) = %v", err)
	}
	if err := verifyWebhookAt(secret, payload, sig, 5*time.Minute, now.Add(6*time.Minute)); !errors.Is(err, ErrSignatureExpired) {
		t.Fatalf("expected ErrSignatureExpired, got %v", err)
	}
	if err := verifyWebhookAt(secret, []byte(`{"tampered":true}`), sig, 5*time.Minute, now); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := VerifyWebhook(secret, body, r.Header.Get(SignatureHeader), time.Minute); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if calls.Add(1) < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dispatcher := NewWebhookDispatcher(WithWebhookRetries(3, 10*time.Millisecond, 30*time.Millisecond))
	if err := dispatcher.Send(context.Background(), srv.URL, secret, map[string]string{"id": "evt_1"}); err != nil {
		t.Fatalf("dispatcher.Send = %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 delivery attempts, got %d", calls.Load())
	}
}

func BenchmarkBusPublishExact(b *testing.B) {
	bus := NewBus()
	defer func() { _ = bus.Close(context.Background()) }()
	_, _ = bus.Subscribe("order.paid", func(_ context.Context, _ Event) error { return nil })
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = bus.Publish(ctx, "order.paid", i)
	}
}

func BenchmarkWebhookSignAndVerify(b *testing.B) {
	secret := []byte("whsec_super_secret_key_123")
	payload := []byte(`{"event":"payment.captured","amount":999}`)
	now := time.Now()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sig, _ := SignWebhook(secret, payload, now)
		_ = verifyWebhookAt(secret, payload, sig, 5*time.Minute, now)
	}
}
