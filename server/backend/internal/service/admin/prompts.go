package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/ozon"
)

// EnsureDefaultPrompts inserts or upgrades untouched built-in Rule V14 prompt templates idempotently.
func (s *Service) EnsureDefaultPrompts(ctx context.Context) error {
	now := s.now()
	for k, content := range ozon.DefaultPromptTemplates() {
		if _, err := s.db.Pool().Exec(ctx, `
			INSERT INTO prompt_templates (key, content, default_content, version, updated_at)
			VALUES ($1, $2, $2, 1, $3)
			ON CONFLICT (key) DO UPDATE SET
				content = CASE
					WHEN prompt_templates.content = prompt_templates.default_content
					  OR prompt_templates.updated_by IS NULL
					THEN EXCLUDED.default_content
					ELSE prompt_templates.content
				END,
				default_content = EXCLUDED.default_content,
				updated_at = $3
			WHERE prompt_templates.default_content <> EXCLUDED.default_content
		`, k, content, now); err != nil {
			return err
		}
	}
	return nil
}

// ListPrompts returns all prompt templates (admin-only).
func (s *Service) ListPrompts(ctx context.Context) ([]PromptTemplateItem, error) {
	if err := s.EnsureDefaultPrompts(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT key, content, default_content, version, updated_by::text, updated_at
		FROM prompt_templates ORDER BY key ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PromptTemplateItem, 0)
	for rows.Next() {
		var item PromptTemplateItem
		if err := rows.Scan(&item.Key, &item.Content, &item.DefaultContent, &item.Version, &item.UpdatedBy, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// UpdatePrompt updates a prompt template's content, bumps version, and writes an audit log.
func (s *Service) UpdatePrompt(ctx context.Context, adminID, key string, req UpdatePromptRequest) (PromptTemplateItem, error) {
	k, content := strings.TrimSpace(key), strings.TrimSpace(req.Content)
	if k == "" || content == "" {
		return PromptTemplateItem{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "key and content are required")
	}
	if err := s.EnsureDefaultPrompts(ctx); err != nil {
		return PromptTemplateItem{}, err
	}
	now := s.now()
	var item PromptTemplateItem
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE prompt_templates SET content = $1, version = version + 1, updated_by = $2, updated_at = $3
			WHERE key = $4
			RETURNING key, content, default_content, version, updated_by::text, updated_at
		`, content, adminID, now, k).Scan(&item.Key, &item.Content, &item.DefaultContent, &item.Version, &item.UpdatedBy, &item.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "prompt template not found")
		}
		if err != nil {
			return err
		}
		return writeAuditTx(ctx, tx, now, adminID, "prompt.update", "prompt_template", k, map[string]any{"version": item.Version})
	})
	return item, err
}

// ResetPrompt restores a prompt template to its built-in default_content and logs an audit entry.
func (s *Service) ResetPrompt(ctx context.Context, adminID, key string) (PromptTemplateItem, error) {
	k := strings.TrimSpace(key)
	if err := s.EnsureDefaultPrompts(ctx); err != nil {
		return PromptTemplateItem{}, err
	}
	now := s.now()
	var item PromptTemplateItem
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE prompt_templates SET content = default_content, version = version + 1, updated_by = $1, updated_at = $2
			WHERE key = $3
			RETURNING key, content, default_content, version, updated_by::text, updated_at
		`, adminID, now, k).Scan(&item.Key, &item.Content, &item.DefaultContent, &item.Version, &item.UpdatedBy, &item.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "prompt template not found")
		}
		if err != nil {
			return err
		}
		return writeAuditTx(ctx, tx, now, adminID, "prompt.reset", "prompt_template", k, map[string]any{"version": item.Version})
	})
	return item, err
}
