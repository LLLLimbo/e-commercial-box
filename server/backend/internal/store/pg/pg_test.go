package pg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestLoadUpMigrationsSorted(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"000002_second.up.sql",
		"000001_first.up.sql",
		"000001_first.down.sql",
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("SELECT 1;"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := LoadUpMigrations(dir)
	if err != nil {
		t.Fatalf("LoadUpMigrations failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 up migrations, got %d", len(got))
	}
	if got[0].Version != "000001_first" || got[1].Version != "000002_second" {
		t.Fatalf("unexpected migration order: %+v", got)
	}
}

func TestPostgresMigrationsAndTxIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := NewPool(ctx, dbURL, 5, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewPool failed: %v", err)
	}
	defer db.Close()

	migrationsDir := filepath.Join("..", "..", "..", "migrations")
	firstApplied, err := db.RunMigrations(ctx, migrationsDir)
	if err != nil {
		t.Fatalf("first RunMigrations failed: %v", err)
	}
	t.Logf("first RunMigrations applied %d files", firstApplied)

	secondApplied, err := db.RunMigrations(ctx, migrationsDir)
	if err != nil {
		t.Fatalf("second RunMigrations failed: %v", err)
	}
	if secondApplied != 0 {
		t.Fatalf("expected idempotent 0 migrations on second run, got %d", secondApplied)
	}

	expectedTables := []string{
		"users", "user_sessions", "sms_verifications",
		"packages", "redemption_batches", "redemption_codes", "quota_ledger",
		"projects", "project_sections", "project_assets", "generation_runs", "section_internal_prompts",
		"prompt_templates", "ai_providers", "provider_call_logs",
		"announcements", "app_releases", "support_groups", "admins", "admin_audit_logs",
	}
	for _, tbl := range expectedTables {
		var exists bool
		err := db.Pool().QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name=$1)`,
			tbl,
		).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("expected table %s to exist (exists=%v, err=%v)", tbl, exists, err)
		}
	}

	// Verify WithTx rolls back on error
	sentinel := errors.New("force rollback")
	phone := "13900009999"
	err = db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `INSERT INTO users(phone, password_hash) VALUES ($1, 'hash')`, phone)
		if execErr != nil {
			return execErr
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	var count int
	if err := db.Pool().QueryRow(ctx, `SELECT count(*) FROM users WHERE phone = $1`, phone).Scan(&count); err != nil {
		t.Fatalf("query rollback check: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected rolled back insert to have count 0, got %d", count)
	}
}
