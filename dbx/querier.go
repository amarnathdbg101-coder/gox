package dbx

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Querier ek common interface hai jise *sql.DB aur *sql.Tx dono implement karte hain.
// Isse aap apni raw SQL queries likhne wale repository functions ko bina duplicate kiye
// normal DB aur transaction dono ke saath chala sakte hain.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Compile-time check ki *sql.DB aur *sql.Tx dono Querier implement karte hain.
var (
	_ Querier = (*sql.DB)(nil)
	_ Querier = (*sql.Tx)(nil)
)

// Exec executes a SQL query and returns the number of rows affected.
func Exec(ctx context.Context, q Querier, query string, args ...any) (int64, error) {
	if q == nil {
		return 0, fmt.Errorf("dbx: querier cannot be nil")
	}
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// QueryOne executes query and scans the first result row into T.
func QueryOne[T any](ctx context.Context, q Querier, query string, args ...any) (T, error) {
	var out T
	if q == nil {
		return out, fmt.Errorf("dbx: querier cannot be nil")
	}
	err := q.QueryRowContext(ctx, query, args...).Scan(&out)
	return out, err
}

// QueryAll executes query and scans all matching rows into []T.
func QueryAll[T any](ctx context.Context, q Querier, query string, args ...any) ([]T, error) {
	if q == nil {
		return nil, fmt.Errorf("dbx: querier cannot be nil")
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []T
	for rows.Next() {
		var item T
		if err := rows.Scan(&item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// WithTimeout query execution ke liye bounded context banata hai taaki slow queries hang na hon.
// Agar parent context me pehle se kam deadline hai toh wahi respect hoti hai.
func WithTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if d <= 0 {
		d = 5 * time.Second
	}
	return context.WithTimeout(ctx, d)
}

// IsNotFound check karta hai ki error sql.ErrNoRows hai ya nahi.
func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

// IsUniqueViolation PostgreSQL duplicate/unique constraint error (SQLSTATE 23505) detect karta hai
// bina service layer ko driver (pgx) se couple kiye.
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, "23505") {
		return true
	}
	return strings.Contains(strings.ToLower(msg), "duplicate key value")
}

// IsForeignKeyViolation PostgreSQL foreign key constraint error (SQLSTATE 23503) detect karta hai.
func IsForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, "23503") {
		return true
	}
	return strings.Contains(strings.ToLower(msg), "violates foreign key constraint")
}

// IsConnectionError reports whether err represents a lost or broken database connection.
func IsConnectionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, driver.ErrBadConn) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection closed") ||
		strings.Contains(msg, "bad connection")
}

// IsTimeout reports whether err is due to a query deadline/timeout or context cancellation.
func IsTimeout(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
