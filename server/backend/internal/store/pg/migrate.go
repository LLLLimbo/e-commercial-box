package pg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

const migrationLockID int64 = 74629104

// MigrationFile represents a single *.up.sql migration script.
type MigrationFile struct {
	Version string
	Path    string
	SQL     string
}

// LoadUpMigrations reads and sorts *.up.sql files from migrationsDir.
func LoadUpMigrations(migrationsDir string) ([]MigrationFile, error) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir %q: %w", migrationsDir, err)
	}

	var files []MigrationFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		version := strings.TrimSuffix(entry.Name(), ".up.sql")
		fullPath := filepath.Join(migrationsDir, entry.Name())
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", fullPath, err)
		}
		files = append(files, MigrationFile{
			Version: version,
			Path:    fullPath,
			SQL:     string(raw),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Version < files[j].Version
	})
	return files, nil
}

// RunMigrations applies all unapplied *.up.sql scripts idempotently under an advisory lock.
func (db *DB) RunMigrations(ctx context.Context, migrationsDir string) (int, error) {
	if db == nil || db.pool == nil {
		return 0, fmt.Errorf("database pool is not initialized")
	}

	migrations, err := LoadUpMigrations(migrationsDir)
	if err != nil {
		return 0, err
	}

	conn, err := db.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return 0, fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID)
	}()

	if err := ensureMigrationsTable(ctx, conn); err != nil {
		return 0, err
	}

	appliedCount := 0
	for _, m := range migrations {
		applied, err := isMigrationApplied(ctx, conn, m.Version)
		if err != nil {
			return appliedCount, err
		}
		if applied {
			continue
		}
		if err := applyOneMigration(ctx, conn, m); err != nil {
			return appliedCount, err
		}
		appliedCount++
	}
	return appliedCount, nil
}

func ensureMigrationsTable(ctx context.Context, q Querier) error {
	_, err := q.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	if err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	return nil
}

func isMigrationApplied(ctx context.Context, q Querier, version string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check migration %q: %w", version, err)
	}
	return exists, nil
}

func applyOneMigration(ctx context.Context, conn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}, m MigrationFile) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration %q: %w", m.Version, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err = tx.Exec(ctx, m.SQL); err != nil {
		return fmt.Errorf("execute migration %q: %w", m.Version, err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, m.Version); err != nil {
		return fmt.Errorf("record migration %q: %w", m.Version, err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration %q: %w", m.Version, err)
	}
	return nil
}
