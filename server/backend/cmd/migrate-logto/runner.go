package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/store/pg"
)

func loadLegacyUsers(ctx context.Context, db *pg.DB, limit int) ([]legacyUserRow, error) {
	query := `SELECT id::text, phone, COALESCE(password_hash, ''), status
		FROM users WHERE logto_sub IS NULL ORDER BY created_at ASC, id ASC`
	var args []any
	if limit > 0 {
		query += ` LIMIT $1`
		args = append(args, limit)
	}
	rows, err := db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []legacyUserRow
	for rows.Next() {
		var u legacyUserRow
		if err := rows.Scan(&u.ID, &u.Phone, &u.PasswordHash, &u.Status); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func migrateSingleUser(ctx context.Context, db *pg.DB, mgmt auth.LogtoManagement, row legacyUserRow) (string, error) {
	phoneDigits, err := auth.FormatLogtoPhone(row.Phone)
	if err != nil {
		return "skipped", nil
	}
	req, hasPassword := buildCreateRequest(row, phoneDigits)
	remote, action, err := createOrLinkUser(ctx, mgmt, req, phoneDigits, hasPassword)
	if err != nil {
		return "", err
	}
	if row.Status == "disabled" && !remote.IsSuspended {
		if err := mgmt.SetSuspended(ctx, remote.ID, true); err != nil {
			return "", fmt.Errorf("sync suspended status: %w", err)
		}
	}
	_, err = db.Pool().Exec(ctx, `
		UPDATE users
		SET logto_sub = $1, has_password = $2,
			status = CASE WHEN $5 THEN 'disabled' ELSE status END,
			updated_at = $3
		WHERE id = $4 AND logto_sub IS NULL
	`, remote.ID, remote.HasPassword, time.Now().UTC(), row.ID, remote.IsSuspended)
	if err != nil {
		return "", err
	}
	return action, nil
}

func buildCreateRequest(row legacyUserRow, phoneDigits string) (auth.CreateLogtoUserRequest, bool) {
	req := auth.CreateLogtoUserRequest{
		PrimaryPhone: phoneDigits,
		CustomData:   map[string]any{"legacyUserId": row.ID},
	}
	if strings.HasPrefix(row.PasswordHash, "$argon2id$") {
		req.PasswordDigest = row.PasswordHash
		req.PasswordAlgorithm = "Argon2id"
		return req, true
	}
	return req, false
}

func createOrLinkUser(ctx context.Context, mgmt auth.LogtoManagement, req auth.CreateLogtoUserRequest, phoneDigits string, hasPassword bool) (auth.LogtoUser, string, error) {
	remote, createErr := mgmt.CreateUser(ctx, req)
	if createErr == nil {
		remote.HasPassword = remote.HasPassword || hasPassword
		return remote, "migrated", nil
	}
	if !auth.IsLogtoConflictError(createErr) {
		return auth.LogtoUser{}, "", createErr
	}
	found, findErr := mgmt.FindUserByPhone(ctx, phoneDigits)
	if findErr != nil || found == nil {
		return auth.LogtoUser{}, "", fmt.Errorf("lookup conflicted user: %v (createErr=%w)", findErr, createErr)
	}
	return *found, "linked", nil
}
