# `dbx` — Lightweight PostgreSQL Helpers for `database/sql`

A zero-dependency Go package that makes Go's standard `database/sql` safe and easy to use with PostgreSQL — **without replacing your raw SQL**.

---

## The Problem

1. **`sql.Open` Doesn't Connect:** `sql.Open` is lazy. Bad credentials or a dead database are only discovered on the first user request.
2. **Dangerous Default Pool Settings:** Go's default `MaxOpenConns(0)` (unlimited) can crash PostgreSQL with `too many clients`, while `MaxIdleConns(2)` causes slow TCP/TLS handshakes on traffic spikes.
3. **Transaction Boilerplate & Panic Leaks:** Forgetting `tx.Rollback()` on an error or panic leaves database locks open.
4. **Race Conditions (Double-Spend / Duplicate Crons):** Concurrent requests or multiple server instances can run the same job or update the same balance at the same time.
5. **Code Duplication:** Functions accepting `*sql.DB` cannot be reused inside `*sql.Tx` without duplicating code.
6. **Driver Coupling:** Checking PostgreSQL error codes (`23505` unique violation) often forces your business logic to import driver-specific packages.

## The Solution

- **100% Raw SQL Control:** No ORM, no query builder. You write fast, exact PostgreSQL queries.
- **Fail-Fast Pool Setup (`Connect` / `ConfigurePool`):** Configures safe pool limits (`25` max open, `5` idle, `1h` lifetime, `15m` idle timeout) and pings immediately. Also works with `pgxpool` via `stdlib.OpenDBFromPool`.
- **Panic-Safe Transactions (`WithTx`):** Automatic commit on `nil`, automatic rollback on error or panic, plus optional retry (`WithRetry`) on transient `40001` / `40P01` errors with jitter.
- **Advisory Locks (`WithAdvisoryLock` / `TryAdvisoryLock`):** Uses transaction-scoped `pg_advisory_xact_lock` with 64-bit FNV-1a hashed keys (auto-releases on commit/rollback; zero connection pool leaks).
- **Unified `Querier` Interface:** Write repository functions once and run them on both `*sql.DB` and `*sql.Tx`.
- **Raw SQL Migrator (`Migrate`):** Runs `.sql` files from `embed.FS` / `fs.FS` in sorted order inside an advisory lock (automatically skips `.down.sql` files).

---

## Quick Start

### 1. Connection & DSN Format

PostgreSQL URL DSN format:
```text
postgres://username:password@localhost:5432/dbname?sslmode=disable&connect_timeout=5
```
- Use `sslmode=disable` only for local development; use `sslmode=require` or `verify-full` in production.
- If using **PgBouncer (Transaction Mode)**, add `?prefer_simple_protocol=true`.

```go
import (
	"github.com/amarn/library/dbx"
	_ "github.com/jackc/pgx/v5/stdlib"
)

db, err := dbx.Connect(ctx, "pgx", dsn,
	dbx.WithMaxOpenConns(25),
	dbx.WithPingTimeout(5*time.Second),
)
if err != nil {
	log.Fatal(err)
}
defer db.Close()
```

### 2. Write Raw SQL Once with `dbx.Querier`

```go
func GetUserEmail(ctx context.Context, q dbx.Querier, id int64) (string, error) {
	ctx, cancel := dbx.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var email string
	err := q.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", id).Scan(&email)
	if dbx.IsNotFound(err) {
		return "", fmt.Errorf("user %d not found", id)
	}
	return email, err
}
```

### 3. Panic-Safe Transactions + Retry

```go
err := dbx.WithTx(ctx, db, func(tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance - $1 WHERE id = $2", 100, 1); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO ledger (account_id, amount) VALUES ($1, $2)", 1, -100)
	return err
}, dbx.WithRetry(3))
```

### 4. Advisory Locks (Prevent Race Conditions)

```go
// Blocking lock (waits until previous holder finishes)
err := dbx.WithAdvisoryLock(ctx, db, "payout:user:42", func(tx *sql.Tx) error {
	// Safe critical section
	return nil
})

// Non-blocking lock (ideal for distributed cron jobs)
acquired, err := dbx.TryAdvisoryLock(ctx, db, "cron:daily-report", func(tx *sql.Tx) error {
	// Runs only on one server instance
	return nil
})
```

### 5. Raw SQL Migrations

```go
//go:embed migrations/*.sql
var migrationsFS embed.FS

if err := dbx.Migrate(ctx, db, migrationsFS, "migrations"); err != nil {
	log.Fatal(err)
}
```

---

## Testing & Debugging SQL with `psql`

```bash
# Connect to PostgreSQL
psql "postgres://appuser:secret@localhost:5432/mydb?sslmode=disable"

# Run a SQL file with strict error stopping
psql "postgres://appuser:secret@localhost:5432/mydb?sslmode=disable" -v ON_ERROR_STOP=1 -f migrations/001_init.sql

# Check query speed and index usage inside psql
EXPLAIN ANALYZE SELECT id, email FROM users WHERE email = 'test@example.com';
```
