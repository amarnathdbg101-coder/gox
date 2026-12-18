package obsx

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const defaultHistogramWindow = 1024

// Counter is a lock-free monotonic atomic int64 counter.
type Counter struct {
	name string
	val  atomic.Int64
}

// Inc increments the counter by 1.
func (c *Counter) Inc() { c.val.Add(1) }

// Add adds delta to the counter (ignored if delta < 0).
func (c *Counter) Add(delta int64) {
	if delta > 0 {
		c.val.Add(delta)
	}
}

// Value returns the current counter value.
func (c *Counter) Value() int64 { return c.val.Load() }

// Gauge is a lock-free atomic int64 gauge that can go up or down.
type Gauge struct {
	name string
	val  atomic.Int64
}

// Set sets the gauge value.
func (g *Gauge) Set(v int64) { g.val.Store(v) }

// Inc increments the gauge by 1.
func (g *Gauge) Inc() { g.val.Add(1) }

// Dec decrements the gauge by 1.
func (g *Gauge) Dec() { g.val.Add(-1) }

// Add adds delta to the gauge.
func (g *Gauge) Add(delta int64) { g.val.Add(delta) }

// Value returns the current gauge value.
func (g *Gauge) Value() int64 { return g.val.Load() }

// HistogramSnapshot summarizes observed latencies or values in milliseconds (or raw float64 units).
type HistogramSnapshot struct {
	Count uint64  `json:"count"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Avg   float64 `json:"avg"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	P99   float64 `json:"p99"`
}

// Histogram records samples in a fixed-size O(1) circular ring buffer to compute sliding-window
// percentiles (P50, P95, P99) with bounded memory.
type Histogram struct {
	name    string
	mu      sync.Mutex
	samples []float64
	pos     int
	filled  int
	count   uint64
	sum     float64
}

// NewHistogram creates a Histogram retaining the most recent windowSize samples (default 1024).
func NewHistogram(name string, windowSize int) *Histogram {
	if windowSize <= 0 {
		windowSize = defaultHistogramWindow
	}
	return &Histogram{
		name:    name,
		samples: make([]float64, windowSize),
	}
}

// Observe records a float64 sample in O(1) time.
func (h *Histogram) Observe(v float64) {
	h.mu.Lock()
	h.samples[h.pos] = v
	h.pos = (h.pos + 1) % len(h.samples)
	if h.filled < len(h.samples) {
		h.filled++
	}
	h.count++
	h.sum += v
	h.mu.Unlock()
}

// ObserveDuration records a time.Duration in milliseconds.
func (h *Histogram) ObserveDuration(d time.Duration) {
	h.Observe(float64(d) / float64(time.Millisecond))
}

// Track returns a deferrable function that records elapsed milliseconds into h.
// Example: defer obsx.Track(h)()
func Track(h *Histogram) func() {
	if h == nil {
		return func() {}
	}
	start := time.Now()
	return func() {
		h.ObserveDuration(time.Since(start))
	}
}

// Snapshot computes Min, Max, Avg, P50, P95, and P99 over the active sliding window.
func (h *Histogram) Snapshot() HistogramSnapshot {
	h.mu.Lock()
	if h.filled == 0 {
		h.mu.Unlock()
		return HistogramSnapshot{}
	}
	buf := make([]float64, h.filled)
	copy(buf, h.samples[:h.filled])
	totalCount := h.count
	totalSum := h.sum
	h.mu.Unlock()

	slices.Sort(buf)
	n := len(buf)
	return HistogramSnapshot{
		Count: totalCount,
		Min:   buf[0],
		Max:   buf[n-1],
		Avg:   totalSum / float64(totalCount),
		P50:   percentile(buf, 0.50),
		P95:   percentile(buf, 0.95),
		P99:   percentile(buf, 0.99),
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := int(float64(n-1) * p)
	if idx < 0 {
		idx = 0
	} else if idx >= n {
		idx = n - 1
	}
	return sorted[idx]
}

// Registry stores named Counters, Gauges, and Histograms safely for concurrent use.
type Registry struct {
	mu         sync.RWMutex
	counters   map[string]*Counter
	gauges     map[string]*Gauge
	histograms map[string]*Histogram
}

// NewRegistry creates an empty metrics Registry.
func NewRegistry() *Registry {
	return &Registry{
		counters:   make(map[string]*Counter),
		gauges:     make(map[string]*Gauge),
		histograms: make(map[string]*Histogram),
	}
}

// Counter returns (or creates) a named Counter.
func (r *Registry) Counter(name string) *Counter {
	r.mu.RLock()
	c, ok := r.counters[name]
	r.mu.RUnlock()
	if ok {
		return c
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok = r.counters[name]; ok {
		return c
	}
	c = &Counter{name: name}
	r.counters[name] = c
	return c
}

// Gauge returns (or creates) a named Gauge.
func (r *Registry) Gauge(name string) *Gauge {
	r.mu.RLock()
	g, ok := r.gauges[name]
	r.mu.RUnlock()
	if ok {
		return g
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if g, ok = r.gauges[name]; ok {
		return g
	}
	g = &Gauge{name: name}
	r.gauges[name] = g
	return g
}

// Histogram returns (or creates) a named Histogram with default window size.
func (r *Registry) Histogram(name string) *Histogram {
	r.mu.RLock()
	h, ok := r.histograms[name]
	r.mu.RUnlock()
	if ok {
		return h
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok = r.histograms[name]; ok {
		return h
	}
	h = NewHistogram(name, defaultHistogramWindow)
	r.histograms[name] = h
	return h
}

// WritePrometheus writes all registered metrics in Prometheus text exposition format.
func (r *Registry) WritePrometheus(w io.Writer) error {
	r.mu.RLock()
	counters := make([]*Counter, 0, len(r.counters))
	for _, c := range r.counters {
		counters = append(counters, c)
	}
	gauges := make([]*Gauge, 0, len(r.gauges))
	for _, g := range r.gauges {
		gauges = append(gauges, g)
	}
	hists := make([]*Histogram, 0, len(r.histograms))
	for _, h := range r.histograms {
		hists = append(hists, h)
	}
	r.mu.RUnlock()

	slices.SortFunc(counters, func(a, b *Counter) int { return strings.Compare(a.name, b.name) })
	for _, c := range counters {
		if _, err := fmt.Fprintf(w, "# TYPE %s counter\n%s %d\n", c.name, c.name, c.Value()); err != nil {
			return err
		}
	}
	slices.SortFunc(gauges, func(a, b *Gauge) int { return strings.Compare(a.name, b.name) })
	for _, g := range gauges {
		if _, err := fmt.Fprintf(w, "# TYPE %s gauge\n%s %d\n", g.name, g.name, g.Value()); err != nil {
			return err
		}
	}
	slices.SortFunc(hists, func(a, b *Histogram) int { return strings.Compare(a.name, b.name) })
	for _, h := range hists {
		snap := h.Snapshot()
		if _, err := fmt.Fprintf(
			w,
			"# TYPE %s summary\n%s{quantile=\"0.5\"} %.4f\n%s{quantile=\"0.95\"} %.4f\n%s{quantile=\"0.99\"} %.4f\n%s_count %d\n",
			h.name, h.name, snap.P50, h.name, snap.P95, h.name, snap.P99, h.name, snap.Count,
		); err != nil {
			return err
		}
	}
	return nil
}
