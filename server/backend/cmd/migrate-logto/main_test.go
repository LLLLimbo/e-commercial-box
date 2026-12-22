package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/store/pg"
)

type fakeMigrateMgmt struct {
	created   []auth.CreateLogtoUserRequest
	suspended map[string]bool
	byPhone   map[string]auth.LogtoUser
}

func (f *fakeMigrateMgmt) GetUser(_ context.Context, sub string) (auth.LogtoUser, error) {
	for _, u := range f.byPhone {
		if u.ID == sub {
			return u, nil
		}
	}
	return auth.LogtoUser{}, os.ErrNotExist
}
func (f *fakeMigrateMgmt) FindUserByPhone(_ context.Context, phone string) (*auth.LogtoUser, error) {
	u, ok := f.byPhone[phone]
	if !ok {
		return nil, nil
	}
	cp := u
	return &cp, nil
}
func (f *fakeMigrateMgmt) VerifyPassword(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (f *fakeMigrateMgmt) UpdatePassword(_ context.Context, _, _ string) error { return nil }
func (f *fakeMigrateMgmt) SetSuspended(_ context.Context, sub string, suspended bool) error {
	f.suspended[sub] = suspended
	return nil
}
func (f *fakeMigrateMgmt) CreateUser(_ context.Context, req auth.CreateLogtoUserRequest) (auth.LogtoUser, error) {
	f.created = append(f.created, req)
	u := auth.LogtoUser{ID: "mig-" + req.PrimaryPhone, PrimaryPhone: req.PrimaryPhone, HasPassword: req.PasswordDigest != ""}
	f.byPhone[req.PrimaryPhone] = u
	return u, nil
}

func TestMigrateLogtoDryRunAndIdempotentExecution(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pg.NewPool(ctx, dbURL, 4, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.RunMigrations(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	pActive := "13700550001"
	pDisabled := "13700550002"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone IN ($1, $2)`, pActive, pDisabled)
	defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone IN ($1, $2)`, pActive, pDisabled) }()

	pwHash, err := auth.HashPassword("LegacyPass123")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Pool().Exec(ctx, `INSERT INTO users (phone, password_hash, status) VALUES ($1, $2, 'active'), ($3, $2, 'disabled')`, pActive, pwHash, pDisabled)
	if err != nil {
		t.Fatal(err)
	}

	mgmt := &fakeMigrateMgmt{suspended: map[string]bool{}, byPhone: map[string]auth.LogtoUser{}}
	dry, err := runMigration(ctx, db, mgmt, migrateOptions{DryRun: true, Limit: 0})
	if err != nil || dry.Migrated < 2 || len(mgmt.created) != 0 {
		t.Fatalf("dry run unexpected: %+v created=%d err=%v", dry, len(mgmt.created), err)
	}

	rep, err := runMigration(ctx, db, mgmt, migrateOptions{DryRun: false, QPS: 0})
	if err != nil || rep.Failed != 0 || rep.Migrated < 2 {
		t.Fatalf("real migration failed: %+v err=%v", rep, err)
	}
	var foundActive bool
	for _, c := range mgmt.created {
		if c.PrimaryPhone == "86"+pActive && c.PasswordAlgorithm == "Argon2id" && strings.HasPrefix(c.PasswordDigest, "$argon2id$") {
			foundActive = true
		}
	}
	if !foundActive {
		t.Fatalf("expected Argon2id import for %s, got %+v", pActive, mgmt.created)
	}
	if !mgmt.suspended["mig-86"+pDisabled] {
		t.Fatalf("expected disabled user suspended in Logto: %+v", mgmt.suspended)
	}

	// Second run must be idempotent (0 new creates for our two rows).
	before := len(mgmt.created)
	if _, err := runMigration(ctx, db, mgmt, migrateOptions{DryRun: false, QPS: 0}); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if len(mgmt.created) != before {
		t.Fatalf("expected idempotent rerun, created %d more", len(mgmt.created)-before)
	}
}

func TestMigrateLogtoLinkPropagatesRemoteSuspended(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pg.NewPool(ctx, dbURL, 4, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.RunMigrations(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	phone := "13700550003"
	phoneDigits := "86" + phone
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone)
	defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone) }()

	var uid string
	if err := db.Pool().QueryRow(ctx, `INSERT INTO users (phone, status) VALUES ($1, 'active') RETURNING id::text`, phone).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oidc/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
		case r.Method == http.MethodPost && r.URL.Path == "/api/users":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "user.phone_already_in_use"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/users":
			_ = json.NewEncoder(w).Encode([]auth.LogtoUser{{
				ID:           "remote-susp-1",
				PrimaryPhone: phoneDigits,
				HasPassword:  true,
				IsSuspended:  true,
			}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	mgmt := auth.NewHTTPLogtoManagement(config.LogtoConfig{
		Endpoint:     srv.URL,
		M2MAppID:     "m2m",
		M2MAppSecret: "secret",
	}, srv.Client())
	action, err := migrateSingleUser(ctx, db, mgmt, legacyUserRow{ID: uid, Phone: phone, Status: "active"})
	if err != nil || action != "linked" {
		t.Fatalf("expected linked, got action=%q err=%v", action, err)
	}
	var gotSub, gotStatus string
	var gotHasPW bool
	if err := db.Pool().QueryRow(ctx, `SELECT COALESCE(logto_sub, ''), status, has_password FROM users WHERE id = $1`, uid).Scan(&gotSub, &gotStatus, &gotHasPW); err != nil {
		t.Fatal(err)
	}
	if gotSub != "remote-susp-1" || gotStatus != "disabled" || !gotHasPW {
		t.Fatalf("unexpected linked row: sub=%q status=%q hasPW=%v", gotSub, gotStatus, gotHasPW)
	}
}
