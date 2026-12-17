package dbx

import (
	"context"
	"database/sql"
	"errors"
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
