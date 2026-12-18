# obsx

Zero-dependency lightweight observability, sliding-window percentile metrics, and secret-redacting structured logging for Go (`github.com/amarnathdbg101-coder/gox/obsx`).

## The Problem

Production Go services need latency percentiles (`p50`, `p95`, `p99`), counters/gauges, a `/metrics` endpoint, and safe structured logs—without pulling heavy telemetry SDKs or accidentally leaking API keys, JWTs, or passwords into log files.

## How `obsx` Solves It

- **Lock-Free Counters & Gauges (`Counter`, `Gauge`):** Atomic `int64` operations with zero lock contention.
- **Ring-Buffer Sliding-Window `Histogram`:** Fixed-memory `O(1)` circular buffer that computes `Min`, `Max`, `Avg`, `P50`, `P95`, `P99` without unbounded slice growth.
- **Prometheus Text Exposition (`WritePrometheus`):** Exposes `/metrics` in standard Prometheus text format with zero external dependencies.
- **Secret-Redacting `slog.Logger` (`NewRedactingLogger`):** Automatically masks `password`, `token`, `secret`, `api_key`, `authorization`, `cookie`, `jwt`, `Bearer ...`, and custom sensitive keys with `[REDACTED]`.

## Quick Start

```go
reg := obsx.NewRegistry()
reqs := reg.Counter("http_requests_total")
lat := reg.Histogram("http_duration_ms")

func handle(w http.ResponseWriter, r *http.Request) {
    reqs.Inc()
    defer obsx.Track(lat)()
    // ...
}

// Expose /metrics
http.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
    w.Header().Set("Content-Type", "text/plain; version=0.0.4")
    _ = reg.WritePrometheus(w)
})

// Secret-safe structured logger
logger := obsx.NewRedactingLogger(os.Stdout, obsx.WithSensitiveKeys("utr"))
logger.Info("auth", slog.String("token", "secret-jwt"), slog.String("user", "u1"))
// Output masks token -> "[REDACTED]"
```
