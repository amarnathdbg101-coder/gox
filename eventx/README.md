# eventx

Zero-dependency in-process event bus and HMAC-signed webhook delivery engine for Go (`github.com/amarnathdbg101-coder/gox/eventx`).

## Features & Highlights

- **In-Process Event Bus (`Bus`):** Exact topics (`"order.paid"`), wildcards (`"order.*"`, `"*"`), `O(1)` `Unsubscribe`, and bounded async worker pools with `Close(ctx)`.
- **One-Time Handlers (`Once`):** `bus.Once("order.paid", fn)` executes handler once on the next event and unsubscribes automatically.
- **Multi-Topic Subscriptions (`SubscribeMulti`):** `bus.SubscribeMulti([]string{"user.created", "user.updated"}, fn)`.
- **Batch Publishing (`PublishBatch`):** `bus.PublishBatch(ctx, ev1, ev2)` dispatches multiple events sequentially and joins handler errors.
- **Incoming Webhook HTTP Middleware (`VerifyWebhookMiddleware`):** 1-line HTTP middleware that verifies incoming `X-Event-Signature` HMAC signatures and rewinds `r.Body`.
- **Replay-Protected Webhook Signing (`SignWebhook`, `VerifyWebhook`):** Generates and verifies `t=<unix>,v1=<hex>` HMAC-SHA256 headers in constant time with configurable replay window tolerance.
- **Reliable `WebhookDispatcher`:** Retries transient `5xx`, `429`, and network errors with jittered exponential backoff while fast-failing non-429 `4xx` client errors.

## Quick Start

### 1. In-Process Event Bus (`Once`, `SubscribeMulti`, `PublishBatch`)

```go
bus := eventx.NewBus(eventx.WithAsyncWorkers(4))
defer bus.Close(context.Background())

// Subscribes across multiple topics
bus.SubscribeMulti([]string{"order.paid", "order.refunded"}, handler)

// One-time execution handler
bus.Once("order.paid", func(ctx context.Context, ev eventx.Event) error {
    log.Println("First order paid!")
    return nil
})

// Publish multiple events in batch
_ = bus.PublishBatch(ctx,
    eventx.Event{Topic: "order.paid", Payload: 101},
    eventx.Event{Topic: "order.paid", Payload: 102},
)
```

### 2. Incoming Webhook Verification Middleware

```go
mux := http.NewServeMux()
mux.Handle("POST /webhook", eventx.VerifyWebhookMiddleware(secret, 5*time.Minute)(webhookHandler))
```

### 3. Outgoing Signed Webhook Delivery

```go
dispatcher := eventx.NewWebhookDispatcher()
err := dispatcher.Send(ctx, "https://partner.example.com/hook", []byte(secret), map[string]any{"event": "order.paid"})
```
