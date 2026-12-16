package dbx

import (
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
)

// HashKey ek human-readable lock name (e.g. "billing:user:42") ko deterministic 64-bit signed int
// me convert karta hai taaki PostgreSQL advisory lock functions me use ho sake.
func HashKey(name string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	return int64(h.Sum64())
}

// WithAdvisoryLock PostgreSQL transaction-scoped advisory lock (pg_advisory_xact_lock) acquire karta hai.
// Agar lock kisi aur ke paas hai toh yeh wait karta hai, aur transaction commit/rollback hote hi
// lock automatically release ho jata hai (zero connection pool leak!).
func WithAdvisoryLock(ctx context.Context, db *sql.DB, key string, fn func(tx *sql.Tx) error, opts ...TxOption) error {
	if key == "" {
		return fmt.Errorf("dbx: advisory lock key cannot be empty")
	}
	if fn == nil {
		return fmt.Errorf("dbx: advisory lock callback fn cannot be nil")
	}

	lockID := HashKey(key)
	return WithTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockID); err != nil {
			return fmt.Errorf("dbx: acquire advisory lock %q: %w", key, err)
		}
		return fn(tx)
	}, opts...)
}

// TryAdvisoryLock non-blocking advisory lock (pg_try_advisory_xact_lock) try karta hai.
// Agar lock busy hai toh wait kiye bina (false, nil) return karta hai — distributed cron jobs ke liye best!
func TryAdvisoryLock(ctx context.Context, db *sql.DB, key string, fn func(tx *sql.Tx) error, opts ...TxOption) (bool, error) {
	if key == "" {
		return false, fmt.Errorf("dbx: advisory lock key cannot be empty")
	}
	if fn == nil {
		return false, fmt.Errorf("dbx: advisory lock callback fn cannot be nil")
	}

	lockID := HashKey(key)
	var acquired bool

	err := WithTx(ctx, db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock($1)", lockID).Scan(&acquired); err != nil {
			return fmt.Errorf("dbx: try advisory lock %q: %w", key, err)
		}
		if !acquired {
			return nil
		}
		return fn(tx)
	}, opts...)

	return acquired, err
}
