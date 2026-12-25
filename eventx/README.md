# `eventx` — In-Process Event Bus & HMAC-Signed Webhooks

A zero-dependency in-process event bus and HMAC-signed webhook delivery engine for Go (`github.com/amarnathdbg101-coder/gox/eventx`).

---

## 🚀 Complete Feature & Method Reference

### 1. In-Process Event Bus (`Bus`)
```go
bus := eventx.NewBus(
	eventx.WithAsyncWorkers(4),
	eventx.WithAsyncQueueSize(1024),
	eventx.WithAsyncErrorHandler(func(ev eventx.Event, err error) {
		log.Println("Async error:", err)
	}),
)
defer bus.Close(context.Background())

// Exact topic or wildcard subscription ("order.*", "*")
subID, _ := bus.Subscribe("order.*", func(ctx context.Context, ev eventx.Event) error {
	return nil
})

// Multi-topic subscription
bus.SubscribeMulti([]string{"order.paid", "order.refunded"}, handler)

// One-time subscription (automatically unsubscribes after 1st event)
bus.Once("system.boot", func(ctx context.Context, ev eventx.Event) error {
	return nil
})

// Synchronous publish
_ = bus.Publish(ctx, "order.paid", payload)

// Asynchronous publish via worker pool
_ = bus.PublishAsync(ctx, "order.paid", payload)

// Batch publish
_ = bus.PublishBatch(ctx, event1, event2)

// O(1) Unsubscribe
bus.Unsubscribe(subID)
```

### 2. HMAC-Signed Webhooks & Dispatcher
```go
// Outgoing signed webhook delivery with exponential backoff + jitter retries
dispatcher := eventx.NewWebhookDispatcher(
	eventx.WithWebhookRetries(4, 100 * time.Millisecond, 5 * time.Second),
)
err := dispatcher.Send(ctx, "https://partner.com/hook", []byte(secret), payload)

// Incoming webhook HTTP middleware (verifies X-Event-Signature and rewinds r.Body)
mux.Handle("POST /webhook", eventx.VerifyWebhookMiddleware(secret, 5 * time.Minute)(handler))
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Option | Description |
| :--- | :--- |
| `eventx.NewBus(opts...)` | Creates in-process event bus |
| `Bus.Subscribe(pattern, fn)` | Registers handler for exact topic or wildcard (`*`, `order.*`) |
| `Bus.SubscribeMulti(patterns, fn)` | Registers handler for multiple topic patterns |
| `Bus.Once(pattern, fn)` | Registers one-time handler that auto-unsubscribes |
| `Bus.Unsubscribe(subID)` | O(1) removal of subscription |
| `Bus.Publish(ctx, topic, payload)` | Synchronous broadcast to matching subscribers |
| `Bus.PublishAsync(ctx, topic, payload)` | Asynchronous dispatch via worker pool |
| `Bus.PublishBatch(ctx, events...)` | Batch publish multiple events |
| `Bus.Close(ctx)` | Gracefully drains async queue and stops workers |
| `eventx.SignWebhook(secret, payload, now)` | Generates `t=<unix>,v1=<hex>` HMAC signature |
| `eventx.VerifyWebhook(secret, payload, header, tolerance)` | Verifies webhook signature against replay attack |
| `eventx.VerifyWebhookMiddleware(secret, tolerance)` | HTTP middleware for verifying incoming webhooks |
| `eventx.NewWebhookDispatcher(opts...)` | Creates reliable outgoing webhook dispatcher with retries |
