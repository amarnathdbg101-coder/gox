package dbx

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

const createMigrationsTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`

// Migrate aapki raw .sql migration files (embed.FS ya os.DirFS) ko sorted order me run karta hai.
// Yeh PostgreSQL advisory lock use karta hai taaki multiple server instances ek saath migrate na karein.
func Migrate(ctx context.Context, db *sql.DB, fsys fs.FS, dir string) error {
	if fsys == nil {
		return fmt.Errorf("dbx: migration fs cannot be nil")
	}
	if dir == "" {
		dir = "."
	}

	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return fmt.Errorf("dbx: read migrations dir %q: %w", dir, err)
	}

	var files []string
	for _, entry := range entries {
		name := entry.Name()
		// Sirf forward .sql files chalayein; .down.sql rollback scripts ko skip karein
		if !entry.IsDir() && strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".down.sql") {
			files = append(files, name)
		}
	}
	sort.Strings(files)

	if len(files) == 0 {
		return nil
	}

	return WithAdvisoryLock(ctx, db, "dbx:schema_migrations", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, createMigrationsTableSQL); err != nil {
			return fmt.Errorf("dbx: create schema_migrations: %w", err)
		}

		applied, err := loadAppliedMigrations(ctx, tx)
		if err != nil {
			return err
		}

		for _, name := range files {
			if applied[name] {
				continue
			}

			fullPath := path.Join(dir, name)
			rawSQL, err := fs.ReadFile(fsys, fullPath)
			if err != nil {
				return fmt.Errorf("dbx: read migration %q: %w", name, err)
			}

			sqlText := strings.TrimSpace(string(rawSQL))
			if sqlText != "" {
				if _, err := tx.ExecContext(ctx, sqlText); err != nil {
					return fmt.Errorf("dbx: execute migration %q: %w", name, err)
				}
			}

			if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", name); err != nil {
				return fmt.Errorf("dbx: record migration %q: %w", name, err)
			}
		}
		return nil
	})
}

// PendingMigrations returns a list of unapplied migration file names without applying them.
func PendingMigrations(ctx context.Context, db *sql.DB, fsys fs.FS, dir string) ([]string, error) {
	if fsys == nil {
		return nil, fmt.Errorf("dbx: migration fs cannot be nil")
	}
	if dir == "" {
		dir = "."
	}

	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("dbx: read migrations dir %q: %w", dir, err)
	}

	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".down.sql") {
			files = append(files, name)
		}
	}
	sort.Strings(files)

	if len(files) == 0 {
		return nil, nil
	}

	applied, err := loadAppliedMigrations(ctx, db)
	if err != nil {
		applied = make(map[string]bool)
	}

	var pending []string
	for _, name := range files {
		if !applied[name] {
			pending = append(pending, name)
		}
	}
	return pending, nil
}

func loadAppliedMigrations(ctx context.Context, q Querier) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("dbx: query schema_migrations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("dbx: scan schema_migrations: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("dbx: iterate schema_migrations: %w", err)
	}
	return applied, nil
}
