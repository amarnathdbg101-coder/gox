package dbx

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// DBHealth holds database connection pool metrics and latency for health checks.
type DBHealth struct {
	Status       string        `json:"status"`
	Latency      time.Duration `json:"latency"`
	LatencyMs    float64       `json:"latency_ms"`
	OpenConns    int           `json:"open_connections"`
	InUse        int           `json:"in_use"`
	Idle         int           `json:"idle"`
	WaitCount    int64         `json:"wait_count"`
	WaitDuration time.Duration `json:"wait_duration"`
}

// HealthCheck performs a database ping and returns comprehensive connection pool health metrics.
// Ideal for production /health/db endpoints.
func HealthCheck(ctx context.Context, db *sql.DB) (DBHealth, error) {
	if db == nil {
		return DBHealth{Status: "down"}, fmt.Errorf("dbx: db cannot be nil")
	}

	start := time.Now()
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		return DBHealth{Status: "down"}, fmt.Errorf("dbx: health check ping failed: %w", err)
	}
	latency := time.Since(start)

	stats := db.Stats()
	return DBHealth{
		Status:       "up",
		Latency:      latency,
		LatencyMs:    float64(latency.Microseconds()) / 1000.0,
		OpenConns:    stats.OpenConnections,
		InUse:        stats.InUse,
		Idle:         stats.Idle,
		WaitCount:    stats.WaitCount,
		WaitDuration: stats.WaitDuration,
	}, nil
}

// Explain runs EXPLAIN on a query and returns the query execution plan lines.
// Invaluable for debugging and optimizing query performance during development.
func Explain(ctx context.Context, q Querier, query string, args ...any) ([]string, error) {
	if q == nil {
		return nil, fmt.Errorf("dbx: querier cannot be nil")
	}

	explainQuery := "EXPLAIN " + query
	rows, err := q.QueryContext(ctx, explainQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("dbx: explain query failed: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, fmt.Errorf("dbx: scan explain line: %w", err)
		}
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dbx: iterate explain plan: %w", err)
	}
	return plan, nil
}
