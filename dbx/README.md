# `dbx` — Lightweight PostgreSQL Helpers for `database/sql`

A zero-dependency Go package that makes Go's standard `database/sql` safe and easy to use with PostgreSQL — **without replacing your raw SQL** (`github.com/amarnathdbg101-coder/gox/dbx`).

---

## Features & Highlights

- **100% Raw SQL Control:** No ORM, no query builder.
- **Generic Query Helpers (`QueryOne[T]`, `QueryAll[T]`, `Exec`):** 1-line query and row scanning for primitive types (`int`, `string`, `time.Time`, etc.) and rows affected.
- **Fail-Fast Pool Setup (`Connect` / `ConfigurePool`):** Configures safe pool limits (`25` max open, `5` idle, `1h` lifetime, `15m` idle timeout) and pings immediately.
- **Panic-Safe Transactions (`WithTx`):** Automatic commit on `nil`, automatic rollback on error or panic, plus optional retry (`WithRetry`) on transient `40001` / `40P01` errors with jitter.
- **Advisory Locks (`WithAdvisoryLock` / `TryAdvisoryLock`):** Transaction-scoped `pg_advisory_xact_lock` with 64-bit FNV-1a hashed keys.
- **Unified `Querier` Interface:** Write repository functions once and run them on both `*sql.DB` and `*sql.Tx`.
- **Raw SQL Migrator (`Migrate` & `PendingMigrations`):** Runs `.sql` files from `embed.FS` / `fs.FS` in sorted order inside an advisory lock and inspects unapplied files with `PendingMigrations`.
- **Error Classification Helpers:** `IsNotFound`, `IsUniqueViolation`, `IsForeignKeyViolation`, `IsConnectionError`, and `IsTimeout`.

---

## Quick Start

### 1. Connection & Generic Query Helpers

```go
db, err := dbx.Connect(ctx, "pgx", dsn)
defer db.Close()

// 1-line query single value
email, err := dbx.QueryOne[string](ctx, db, "SELECT email FROM users WHERE id = $1", 42)

// 1-line query slice of values
userIDs, err := dbx.QueryAll[int64](ctx, db, "SELECT id FROM users WHERE active = $1", true)

// 1-line exec returning rowsAffected
count, err := dbx.Exec(ctx, db, "DELETE FROM sessions WHERE expired_at < NOW()")
```

### 2. Panic-Safe Transactions + Advisory Locks

```go
err := dbx.WithAdvisoryLock(ctx, db, "payout:user:42", func(tx *sql.Tx) error {
	// Transaction-scoped lock automatically released on commit/rollback
	return processPayout(ctx, tx, 42)
})
```

### 3. Migrations & Pending Inspection

```go
//go:embed migrations/*.sql
var migrationsFS embed.FS

// Inspect pending migration files
pending, err := dbx.PendingMigrations(ctx, db, migrationsFS, "migrations")

// Apply raw SQL migrations
err = dbx.Migrate(ctx, db, migrationsFS, "migrations")
```
