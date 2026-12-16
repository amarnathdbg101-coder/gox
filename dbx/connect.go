package dbx

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// poolConfig connection pool aur startup ping ke settings hold karta hai.
type poolConfig struct {
	maxOpenConns    int
	maxIdleConns    int
	connMaxLifetime time.Duration
	connMaxIdleTime time.Duration
	pingTimeout     time.Duration
}

// PoolOption functional option hai jo connection pool behavior customize karta hai.
type PoolOption func(*poolConfig)

// WithMaxOpenConns ek time par max open DB connections set karta hai (default: 25).
func WithMaxOpenConns(n int) PoolOption {
	return func(c *poolConfig) {
		if n > 0 {
			c.maxOpenConns = n
		}
	}
}

// WithMaxIdleConns pool me warm idle connections ki count set karta hai (default: 5).
func WithMaxIdleConns(n int) PoolOption {
	return func(c *poolConfig) {
		if n >= 0 {
			c.maxIdleConns = n
		}
	}
}

// WithConnMaxLifetime connection ki max age set karta hai (default: 1h).
func WithConnMaxLifetime(d time.Duration) PoolOption {
	return func(c *poolConfig) {
		if d > 0 {
			c.connMaxLifetime = d
		}
	}
}

// WithConnMaxIdleTime idle connection close hone ka timeout set karta hai (default: 15m).
func WithConnMaxIdleTime(d time.Duration) PoolOption {
	return func(c *poolConfig) {
		if d > 0 {
			c.connMaxIdleTime = d
		}
	}
}

// WithPingTimeout startup ping ka timeout set karta hai (default: 5s).
func WithPingTimeout(d time.Duration) PoolOption {
	return func(c *poolConfig) {
		if d > 0 {
			c.pingTimeout = d
		}
	}
}

// Connect database/sql se connection open karta hai, safe pool defaults lagata hai,
// aur fail-fast ping karke verify karta hai ki PostgreSQL reachable hai.
// Note: PgBouncer (Transaction Mode) ke saath DSN me "?prefer_simple_protocol=true" use karein.
func Connect(ctx context.Context, driverName, dsn string, opts ...PoolOption) (*sql.DB, error) {
	if driverName == "" {
		return nil, fmt.Errorf("dbx: driverName cannot be empty")
	}
	if dsn == "" {
		return nil, fmt.Errorf("dbx: dsn cannot be empty")
	}

	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("dbx: open %s: %w", driverName, err)
	}

	cfg := ConfigurePool(db, opts...)

	pingCtx, cancel := context.WithTimeout(ctx, cfg.pingTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close() // Startup fail par connection leak bachayein
		return nil, fmt.Errorf("dbx: ping failed: %w", err)
	}

	return db, nil
}

// ConfigurePool kisi bhi existing *sql.DB (jaise stdlib.OpenDBFromPool) par safe pool limits apply karta hai.
func ConfigurePool(db *sql.DB, opts ...PoolOption) poolConfig {
	cfg := poolConfig{
		maxOpenConns:    25,
		maxIdleConns:    5,
		connMaxLifetime: 1 * time.Hour,
		connMaxIdleTime: 15 * time.Minute,
		pingTimeout:     5 * time.Second,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if db != nil {
		db.SetMaxOpenConns(cfg.maxOpenConns)
		db.SetMaxIdleConns(cfg.maxIdleConns)
		db.SetConnMaxLifetime(cfg.connMaxLifetime)
		db.SetConnMaxIdleTime(cfg.connMaxIdleTime)
	}
	return cfg
}

// PoolStats connection pool ki current health metrics return karta hai (monitoring ke liye).
func PoolStats(db *sql.DB) sql.DBStats {
	if db == nil {
		return sql.DBStats{}
	}
	return db.Stats()
}
