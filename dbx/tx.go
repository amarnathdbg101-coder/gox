package dbx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// txConfig transaction ke options hold karta hai.
type txConfig struct {
	isolation  sql.IsolationLevel
	readOnly   bool
	maxRetries int
	retryDelay time.Duration
}

// TxOption functional option hai jo WithTx behavior customize karta hai.
type TxOption func(*txConfig)

// WithIsolation transaction ka isolation level set karta hai (e.g., sql.LevelSerializable).
func WithIsolation(level sql.IsolationLevel) TxOption {
	return func(c *txConfig) {
		c.isolation = level
	}
}

// WithReadOnly transaction ko read-only mark karta hai.
func WithReadOnly() TxOption {
	return func(c *txConfig) {
		c.readOnly = true
	}
}

// WithRetry transient PostgreSQL serialization (40001) ya deadlock (40P01) errors par
// transaction ko safely retry karta hai.
func WithRetry(maxAttempts int) TxOption {
	return func(c *txConfig) {
		if maxAttempts > 1 {
			c.maxRetries = maxAttempts
		}
	}
}

// WithTx ek panic-safe transaction wrapper hai.
// fn error de ya panic kare -> automatic Rollback. fn nil return kare -> Commit.
func WithTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error, opts ...TxOption) error {
	if db == nil {
		return errors.New("dbx: db cannot be nil")
	}
	if fn == nil {
		return errors.New("dbx: tx callback fn cannot be nil")
	}

	cfg := txConfig{
		maxRetries: 1,
		retryDelay: 25 * time.Millisecond,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	var lastErr error
	for attempt := 0; attempt < cfg.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff + jitter taaki saare goroutines ek hi millisecond par retry na karein
			base := cfg.retryDelay * time.Duration(1<<(attempt-1))
			jitter := time.Duration(rand.Int64N(int64(cfg.retryDelay) + 1))
			timer := time.NewTimer(base + jitter)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}

		err := runSingleTx(ctx, db, &cfg, fn)
		if err == nil {
			return nil
		}
		lastErr = err

		if !isRetryableTxError(err) || ctx.Err() != nil {
			return err
		}
	}

	return lastErr
}

// runSingleTx ek single transaction lifecycle (Begin -> fn -> Commit/Rollback + panic recovery) execute karta hai.
func runSingleTx(ctx context.Context, db *sql.DB, cfg *txConfig, fn func(tx *sql.Tx) error) (err error) {
	txOpts := &sql.TxOptions{
		Isolation: cfg.isolation,
		ReadOnly:  cfg.readOnly,
	}

	tx, err := db.BeginTx(ctx, txOpts)
	if err != nil {
		return fmt.Errorf("dbx: begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p) // Rollback ke baad original panic propagate karein
		} else if err != nil {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = errors.Join(err, fmt.Errorf("dbx: rollback: %w", rbErr))
			}
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("dbx: commit tx: %w", err)
	}
	return nil
}

// isRetryableTxError PostgreSQL ke transient SQLSTATE 40001 (serialization_failure)
// aur 40P01 (deadlock_detected) errors ko detect karta hai bina driver dependency ke.
func isRetryableTxError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	// Zero-allocation fast-path for standard PostgreSQL SQLSTATE codes
	if strings.Contains(msg, "40001") || strings.Contains(msg, "40P01") {
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "40p01") ||
		strings.Contains(lower, "deadlock detected") ||
		strings.Contains(lower, "could not serialize access")
}
