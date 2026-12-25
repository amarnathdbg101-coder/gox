package dbx

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// --- Minimal In-Memory Mock Driver for Zero-Dependency Unit Tests ---

type mockState struct {
	mu           sync.Mutex
	pingErr      error
	execErrs     []error
	executedSQL  []string
	commits      int
	rollbacks    int
	tryLockGrant bool
	appliedMigs  []string
}

type mockDriver struct{ state *mockState }
type mockConn struct{ state *mockState }
type mockTx struct{ state *mockState }
type mockRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (d *mockDriver) Open(_ string) (driver.Conn, error) {
	return &mockConn{state: d.state}, nil
}

func (c *mockConn) Prepare(_ string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *mockConn) Close() error                          { return nil }
func (c *mockConn) Begin() (driver.Tx, error)             { return &mockTx{state: c.state}, nil }
func (c *mockConn) BeginTx(_ context.Context, _ driver.TxOptions) (driver.Tx, error) {
	return &mockTx{state: c.state}, nil
}

func (c *mockConn) Ping(_ context.Context) error {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	return c.state.pingErr
}

func (c *mockConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.executedSQL = append(c.state.executedSQL, query)
	if len(c.state.execErrs) > 0 {
		err := c.state.execErrs[0]
		c.state.execErrs = c.state.execErrs[1:]
		if err != nil {
			return nil, err
		}
	}
	return driver.RowsAffected(1), nil
}

func (c *mockConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.executedSQL = append(c.state.executedSQL, query)

	if strings.Contains(query, "pg_try_advisory_xact_lock") {
		return &mockRows{
			cols: []string{"pg_try_advisory_xact_lock"},
			data: [][]driver.Value{{c.state.tryLockGrant}},
		}, nil
	}
	if strings.Contains(query, "SELECT version FROM schema_migrations") {
		rows := make([][]driver.Value, 0, len(c.state.appliedMigs))
		for _, v := range c.state.appliedMigs {
			rows = append(rows, []driver.Value{v})
		}
		return &mockRows{cols: []string{"version"}, data: rows}, nil
	}
	return &mockRows{cols: []string{"ok"}, data: [][]driver.Value{{"ok"}}}, nil
}

func (t *mockTx) Commit() error {
	t.state.mu.Lock()
	defer t.state.mu.Unlock()
	t.state.commits++
	return nil
}

func (t *mockTx) Rollback() error {
	t.state.mu.Lock()
	defer t.state.mu.Unlock()
	t.state.rollbacks++
	return nil
}

func (r *mockRows) Columns() []string { return r.cols }
func (r *mockRows) Close() error      { return nil }
func (r *mockRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

var (
	regOnce   sync.Once
	sharedSt  = &mockState{tryLockGrant: true}
)

func openMockDB(t *testing.T, setup func(s *mockState)) (*sql.DB, *mockState) {
	t.Helper()
	regOnce.Do(func() {
		sql.Register("dbxmock", &mockDriver{state: sharedSt})
	})
	sharedSt.mu.Lock()
	sharedSt.pingErr = nil
	sharedSt.execErrs = nil
	sharedSt.executedSQL = nil
	sharedSt.commits = 0
	sharedSt.rollbacks = 0
	sharedSt.tryLockGrant = true
	sharedSt.appliedMigs = nil
	if setup != nil {
		setup(sharedSt)
	}
	sharedSt.mu.Unlock()

	db, err := Connect(context.Background(), "dbxmock", "postgres://mock:mock@localhost/db")
	if err != nil && setup == nil {
		t.Fatalf("Connect failed: %v", err)
	}
	return db, sharedSt
}

// --- Tests ---

func TestConnectFailFastPing(t *testing.T) {
	regOnce.Do(func() {
		sql.Register("dbxmock", &mockDriver{state: sharedSt})
	})
	sharedSt.mu.Lock()
	sharedSt.pingErr = errors.New("connection refused")
	sharedSt.mu.Unlock()

	db, err := Connect(context.Background(), "dbxmock", "postgres://u:p@localhost:5432/app", WithPingTimeout(50*time.Millisecond))
	if err == nil || db != nil {
		t.Fatalf("expected nil db and ping error, got db=%v err=%v", db, err)
	}
}

func TestGenericQueryHelpersAndPendingMigrations(t *testing.T) {
	db, st := openMockDB(t, nil)
	defer func() { _ = db.Close() }()

	// 1. Exec helper
	n, err := Exec(context.Background(), db, "UPDATE users SET active = $1", true)
	if err != nil || n != 1 {
		t.Fatalf("Exec failed: n=%d err=%v", n, err)
	}

	// 2. QueryOne helper
	val, err := QueryOne[string](context.Background(), db, "SELECT name FROM users WHERE id = $1", 1)
	if err != nil || val != "ok" {
		t.Fatalf("QueryOne failed: val=%q err=%v", val, err)
	}

	// 3. QueryAll helper
	st.mu.Lock()
	st.appliedMigs = []string{"001.sql", "002.sql"}
	st.mu.Unlock()

	vals, err := QueryAll[string](context.Background(), db, "SELECT version FROM schema_migrations")
	if err != nil || len(vals) != 2 || vals[0] != "001.sql" {
		t.Fatalf("QueryAll failed: vals=%v err=%v", vals, err)
	}

	// 4. PendingMigrations helper
	fsys := fstest.MapFS{
		"migrations/001.sql": {Data: []byte("SELECT 1;")},
		"migrations/002.sql": {Data: []byte("SELECT 2;")},
		"migrations/003.sql": {Data: []byte("SELECT 3;")},
	}
	pending, err := PendingMigrations(context.Background(), db, fsys, "migrations")
	if err != nil || len(pending) != 1 || pending[0] != "003.sql" {
		t.Fatalf("PendingMigrations failed: pending=%v err=%v", pending, err)
	}

	// 5. IsConnectionError and IsTimeout
	if !IsConnectionError(errors.New("connection refused")) {
		t.Error("expected IsConnectionError to return true for connection refused")
	}
	if !IsTimeout(context.DeadlineExceeded) {
		t.Error("expected IsTimeout to return true for DeadlineExceeded")
	}
}

func TestWithTxCommitRollbackPanicAndRetry(t *testing.T) {
	db, st := openMockDB(t, nil)
	defer func() { _ = db.Close() }()

	// 1. Commit case
	err := WithTx(context.Background(), db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(context.Background(), "INSERT INTO users(id) VALUES($1)", 1)
		return err
	})
	if err != nil || st.commits != 1 || st.rollbacks != 0 {
		t.Fatalf("commit test failed: err=%v commits=%d rollbacks=%d", err, st.commits, st.rollbacks)
	}

	// 2. Panic recovery -> must rollback AND re-panic
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic to propagate after rollback")
			}
		}()
		_ = WithTx(context.Background(), db, func(tx *sql.Tx) error {
			panic("boom")
		})
	}()
	if st.rollbacks != 1 {
		t.Fatalf("expected rollback on panic, got %d", st.rollbacks)
	}

	// 3. Retry on transient SQLSTATE 40001
	attempts := 0
	err = WithTx(context.Background(), db, func(tx *sql.Tx) error {
		attempts++
		if attempts < 3 {
			return errors.New("ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)")
		}
		return nil
	}, WithRetry(3))
	if err != nil || attempts != 3 {
		t.Fatalf("expected retry to succeed on 3rd attempt, got attempts=%d err=%v", attempts, err)
	}
}

func TestAdvisoryLocks(t *testing.T) {
	if HashKey("job:a") == HashKey("job:b") {
		t.Fatal("expected distinct hashes for distinct keys")
	}
	if HashKey("job:a") != HashKey("job:a") {
		t.Fatal("expected deterministic hash")
	}

	db, st := openMockDB(t, nil)
	defer func() { _ = db.Close() }()

	// Blocking lock
	err := WithAdvisoryLock(context.Background(), db, "billing:run", func(tx *sql.Tx) error {
		return nil
	})
	if err != nil {
		t.Fatalf("WithAdvisoryLock failed: %v", err)
	}
	if len(st.executedSQL) == 0 || !strings.Contains(st.executedSQL[0], "pg_advisory_xact_lock") {
		t.Fatalf("expected pg_advisory_xact_lock query, got %v", st.executedSQL)
	}

	// Non-blocking TryAdvisoryLock when busy -> fn must NOT run
	st.mu.Lock()
	st.tryLockGrant = false
	st.mu.Unlock()

	ran := false
	acquired, err := TryAdvisoryLock(context.Background(), db, "billing:run", func(tx *sql.Tx) error {
		ran = true
		return nil
	})
	if err != nil || acquired || ran {
		t.Fatalf("expected acquired=false, ran=false, err=nil; got acquired=%v ran=%v err=%v", acquired, ran, err)
	}
}

func TestMigrateRawSQL(t *testing.T) {
	db, st := openMockDB(t, nil)
	defer func() { _ = db.Close() }()

	st.mu.Lock()
	st.appliedMigs = []string{"001_users.sql"}
	st.mu.Unlock()

	fsys := fstest.MapFS{
		"migrations/001_users.sql":       {Data: []byte("CREATE TABLE users(id INT);")},
		"migrations/002_orders.sql":      {Data: []byte("CREATE TABLE orders(id INT);")},
		"migrations/002_orders.down.sql": {Data: []byte("DROP TABLE orders;")},
		"migrations/readme.txt":          {Data: []byte("ignore non-sql")},
	}

	if err := Migrate(context.Background(), db, fsys, "migrations"); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	joined := strings.Join(st.executedSQL, "\n")
	if strings.Contains(joined, "CREATE TABLE users") {
		t.Errorf("001_users.sql was already applied, should have been skipped")
	}
	if strings.Contains(joined, "DROP TABLE orders") {
		t.Errorf("002_orders.down.sql should never run during forward Migrate")
	}
	if !strings.Contains(joined, "CREATE TABLE orders") {
		t.Errorf("002_orders.sql should have executed")
	}
}

func BenchmarkHashKey(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = HashKey("invoice:user:42")
	}
}

func TestErrorHelpersAndNilPoolStats(t *testing.T) {
	// PoolStats(nil) must not panic
	_ = PoolStats(nil)

	if !IsNotFound(sql.ErrNoRows) || IsNotFound(errors.New("other")) {
		t.Error("IsNotFound failed")
	}
	if !IsUniqueViolation(errors.New("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)")) {
		t.Error("IsUniqueViolation failed")
	}
	if !IsForeignKeyViolation(errors.New("ERROR: insert or update on table violates foreign key constraint (SQLSTATE 23503)")) {
		t.Error("IsForeignKeyViolation failed")
	}

	// Nil callback guard
	db, _ := openMockDB(t, nil)
	defer func() { _ = db.Close() }()
	if err := WithTx(context.Background(), db, nil); err == nil {
		t.Error("expected error when WithTx callback is nil")
	}
	if err := WithAdvisoryLock(context.Background(), db, "k", nil); err == nil {
		t.Error("expected error when WithAdvisoryLock callback is nil")
	}
}

func TestHealthCheckAndExplain(t *testing.T) {
	db, _ := openMockDB(t, nil)
	defer func() { _ = db.Close() }()

	health, err := HealthCheck(context.Background(), db)
	if err != nil || health.Status != "up" {
		t.Fatalf("HealthCheck failed: status=%s err=%v", health.Status, err)
	}

	plan, err := Explain(context.Background(), db, "SELECT * FROM users")
	if err != nil {
		t.Fatalf("Explain failed: err=%v", err)
	}
	if len(plan) == 0 {
		t.Fatal("expected non-empty explain plan")
	}
}
