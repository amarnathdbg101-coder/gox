# `dbx` — Lightweight PostgreSQL Helpers for `database/sql`

A zero-dependency Go package that makes Go's standard `database/sql` safe, robust, and ergonomic with PostgreSQL — without replacing your raw SQL (`github.com/amarnathdbg101-coder/gox/dbx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Connection & Fail-Safe Pooling (`Connect`)
```go
db, err := dbx.Connect(ctx, "pgx", dsn,
	dbx.WithMaxOpenConns(25),
	dbx.WithMaxIdleConns(5),
	dbx.WithConnMaxLifetime(1 * time.Hour),
	dbx.WithConnMaxIdleTime(15 * time.Minute),
	dbx.WithPingTimeout(5 * time.Second),
)
defer db.Close()

stats := dbx.PoolStats(db)
```

### 2. Unified Querier & Generic Query Helpers (`Querier`, `QueryOne`, `QueryAll`, `Exec`)
```go
// Write repository functions once using Querier interface (works on both *sql.DB and *sql.Tx)
func GetUser(ctx context.Context, q dbx.Querier, id int64) (string, error) {
	return dbx.QueryOne[string](ctx, q, "SELECT email FROM users WHERE id = $1", id)
}

// Query all matching rows into slice []T
ids, err := dbx.QueryAll[int64](ctx, db, "SELECT id FROM users WHERE active = $1", true)

// 1-line Exec returning rowsAffected
rowsAffected, err := dbx.Exec(ctx, db, "DELETE FROM sessions WHERE expired_at < NOW()")
```

### 3. Panic-Safe Transactions & Retry (`WithTx`, `WithRetry`)
```go
err := dbx.WithTx(ctx, db, func(tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "UPDATE accounts SET balance = balance - 100 WHERE id = 1")
	return err
}, dbx.WithIsolation(sql.LevelSerializable), dbx.WithReadOnly(), dbx.WithRetry(3))
```

### 4. Advisory Locks & Migrations (`WithAdvisoryLock`, `Migrate`, `PendingMigrations`)
```go
// Prevent race conditions / double crons
err := dbx.WithAdvisoryLock(ctx, db, "billing:user:42", func(tx *sql.Tx) error {
	return nil
})

// Check unapplied migration files
pending, err := dbx.PendingMigrations(ctx, db, migrationsFS, "migrations")

// Run raw SQL migrations inside advisory lock
err = dbx.Migrate(ctx, db, migrationsFS, "migrations")
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Option | Description |
| :--- | :--- |
| `dbx.Connect(ctx, driver, dsn, opts...)` | Opens DB pool and pings immediately (fail-fast) |
| `dbx.ConfigurePool(db, opts...)` | Applies safe pool limits to existing `*sql.DB` |
| `dbx.PoolStats(db)` | Returns current connection pool statistics |
| `dbx.QueryOne[T](ctx, q, sql, args...)` | Queries and scans single row into `T` |
| `dbx.QueryAll[T](ctx, q, sql, args...)` | Queries and scans rows into `[]T` |
| `dbx.Exec(ctx, q, sql, args...)` | Executes query and returns `rowsAffected` int64 |
| `dbx.WithTx(ctx, db, fn, opts...)` | Panic-safe transaction with commit/rollback |
| `dbx.WithAdvisoryLock(ctx, db, key, fn, opts...)` | Transaction-scoped blocking advisory lock |
| `dbx.TryAdvisoryLock(ctx, db, key, fn, opts...)` | Non-blocking advisory lock returning `(acquired, err)` |
| `dbx.Migrate(ctx, db, fsys, dir)` | Runs sorted `.sql` migrations inside advisory lock |
| `dbx.PendingMigrations(ctx, db, fsys, dir)` | Lists unapplied migration file names |
| Error Helpers | `IsNotFound(err)`, `IsUniqueViolation(err)`, `IsForeignKeyViolation(err)`, `IsConnectionError(err)`, `IsTimeout(err)` |
