# `obsx` — Lightweight Telemetry, Percentile Metrics & Redacting Logger

A zero-dependency observability library for Go featuring **lock-free counters and gauges**, a **ring-buffer sliding-window histogram** ($p50, p95, p99$), **Prometheus text exposition**, and a **secret-redacting `slog.Logger`** (`github.com/amarnathdbg101-coder/gox/obsx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Lock-Free Metrics & Histogram (`Counter`, `Gauge`, `Histogram`)
```go
reg := obsx.NewRegistry()

// Lock-free atomic counter & gauge
reqCounter := reg.Counter("http_requests_total")
activeGauge := reg.Gauge("active_connections")

reqCounter.Inc()
activeGauge.Set(42)

// Ring-buffer sliding-window histogram (p50, p95, p99 percentiles)
durationHisto := reg.Histogram("http_request_duration_ms")
durationHisto.Observe(45.2)

// Automatic timing helper
defer obsx.Track(durationHisto)()
```

### 2. Prometheus Exposition Endpoint (`WritePrometheus`)
```go
// Expose /metrics endpoint in Prometheus text format (0 dependencies)
http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_ = reg.WritePrometheus(w)
})
```

### 3. Leak-Proof Structured Logging (`NewRedactingLogger`)
```go
// Automatically redacts passwords, tokens, API keys, JWTs, and bearer headers
logger := obsx.NewRedactingLogger(os.Stdout,
	obsx.WithSensitiveKeys("utr", "ssn"),
)

logger.Info("user login",
	slog.String("user", "amarnath"),
	slog.String("token", "secret-bearer-jwt-token"), // Output: "[REDACTED]"
	slog.String("password", "p@ssword123"),          // Output: "[REDACTED]"
)
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `obsx.NewRegistry()` | Constructs a thread-safe metrics registry |
| `Registry.Counter(name)` | Retrieves or creates a lock-free atomic `Counter` |
| `Registry.Gauge(name)` | Retrieves or creates a lock-free atomic `Gauge` |
| `Registry.Histogram(name, opts...)` | Retrieves or creates a ring-buffer `Histogram` |
| `Registry.WritePrometheus(w)` | Serializes metrics into Prometheus text format |
| `Counter.Inc()` / `Counter.Add(n)` | Increments atomic counter value |
| `Gauge.Set(n)` / `Gauge.Inc()` | Sets or modifies gauge value |
| `Histogram.Observe(val)` | Records sample value into sliding window histogram |
| `Histogram.Percentile(p)` | Calculates percentile value ($p50, p95, p99$) |
| `obsx.Track(histogram)` | Returns `func()` timer that records elapsed duration on `defer` |
| `obsx.NewRedactingLogger(w, opts...)` | Constructs a secret-redacting `slog.Logger` |
| `obsx.WithSensitiveKeys(keys...)` | Adds custom field names to secret redaction list |
