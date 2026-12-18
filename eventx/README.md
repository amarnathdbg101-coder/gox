# eventx

Zero-dependency in-process event bus and HMAC-signed webhook delivery engine for Go (`github.com/amarnathdbg101-coder/gox/eventx`).

## The Problem

Modern backends need decoupled domain events (`order.paid` -> send email, update analytics, trigger webhook) and secure outgoing/incoming webhooks. Implementing this repeatedly leads to:
- Tight coupling between services or fragile goroutine fire-and-forget calls that crash on panics or drop events on shutdown.
- Unsigned webhooks or naive HMAC checks without timestamp replay protection.
- Missing exponential backoff on transient `5xx`/`429` webhook failures.

## How `eventx` Solves It

- **In-Process Event Bus (`Bus`):** Supports exact topics (`"order.paid"`), prefix wildcards (`"order.*"`, `"*"`), `O(1)` `Unsubscribe`, panic recovery (`*PanicError`), and bounded async worker pools with graceful `Close(ctx)` draining.
- **Replay-Protected Webhook Signing (`SignWebhook`, `VerifyWebhook`):** Generates and verifies `t=<unix>,v1=<hex>` HMAC-SHA256 headers in constant time with configurable timestamp tolerance.
- **Reliable `WebhookDispatcher`:** Marshals JSON payloads, attaches `X-Event-Signature`, and retries transient `5xx`, `429`, and network errors with jittered exponential backoff (while fast-failing permanent `4xx` errors).

## Quick Start

```go
bus := eventx.NewBus(eventx.WithAsyncWorkers(4))
defer bus.Close(context.Background())

subID, _ := bus.Subscribe("order.*", func(ctx context.Context, ev eventx.Event) error {
    log.Printf("received %s: %+v", ev.Topic, ev.Payload)
    return nil
})
defer bus.Unsubscribe(subID)

_ = bus.PublishAsync(ctx, "order.paid", map[string]any{"order_id": 42})

// Outgoing signed webhook
dispatcher := eventx.NewWebhookDispatcher()
err := dispatcher.Send(ctx, "https://partner.example.com/hook", []byte(secret), map[string]any{"event": "order.paid"})

// Incoming webhook verification (5-minute replay window)
if err := eventx.VerifyWebhook([]byte(secret), rawBody, r.Header.Get(eventx.SignatureHeader), 5*time.Minute); err != nil {
    http.Error(w, "invalid signature", http.StatusUnauthorized)
    return
}
```
