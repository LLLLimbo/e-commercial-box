package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

var defaultPromptSeeds = map[string]string{
	"grounding":   "Rule V13 Grounding: Anchor strictly to primary product image identity and verified seller facts.",
	"analysis":    "Rule V13 Analysis: Extract product structure, visible prints, and source-bound facts in Russian/Chinese JSON.",
	"planning":    "Rule V13 Planning: Plan Ozon 3:4 catalog and rich detail slots with buyer-question alignment.",
	"direction":   "Rule V13 Direction: Compose ru-RU copy, safe margins, and normalized reference crop windows.",
	"image":       "Rule V13 Image: Render exact 3:4 Ozon commercial visual preserving product fidelity and ru-RU typography.",
	"review":      "Rule V13 Review: Verify sale quantity consistency, member bindings, and zero fabricated claims.",
	"composition": "Rule V13 Composition: Enforce bundle complete hero framing and multipack unit accuracy.",
}

// EnsureDefaultPrompts inserts missing built-in prompt template keys idempotently.
func (s *Service) EnsureDefaultPrompts(ctx context.Context) error {
	now := s.now()
	for k, content := range defaultPromptSeeds {
		if _, err := s.db.Pool().Exec(ctx, `
			INSERT INTO prompt_templates (key, content, default_content, version, updated_at)
			VALUES ($1, $2, $2, 1, $3)
			ON CONFLICT (key) DO NOTHING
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
	k := strings.TrimSpace(key)
	content := strings.TrimSpace(req.Content)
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

// PreviewPrompt renders an admin-only sample prompt assembly aligned with admin console PromptPreviewResponse.
func (s *Service) PreviewPrompt(ctx context.Context, req PromptPreviewRequest) (PromptPreviewResponse, error) {
	key := firstNonBlank(req.Key, "direction")
	if err := s.EnsureDefaultPrompts(ctx); err != nil {
		return PromptPreviewResponse{}, err
	}
	var tplContent string
	var version int
	err := s.db.Pool().QueryRow(ctx, `SELECT content, version FROM prompt_templates WHERE key = $1`, key).Scan(&tplContent, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return PromptPreviewResponse{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "prompt template not found")
	}
	if err != nil {
		return PromptPreviewResponse{}, err
	}
	if override := firstNonBlank(req.ContentOverride, req.Content); override != "" {
		tplContent = override
	}
	mode := firstNonBlank(req.Mode, "single")
	title, specs, members := buildSampleContext(mode, req)
	sections := []PromptPreviewSection{
		{Title: "System Template (" + key + ")", Content: tplContent},
		{Title: "Ozon Context (" + mode + ")", Content: fmt.Sprintf("Platform: Ozon (ru-RU, 3:4)\nTitle: %s\nSpecs: %s\nMembers: %s", title, specs, members)},
	}
	assembled := fmt.Sprintf("[ADMIN PREVIEW | key=%s | v%d | mode=%s]\n%s\n\n%s", key, version, mode, sections[0].Content, sections[1].Content)
	return PromptPreviewResponse{
		Key:             key,
		Version:         version,
		AssembledPrompt: assembled,
		Sections:        sections,
		Warnings:        []string{},
	}, nil
}

func buildSampleContext(mode string, req PromptPreviewRequest) (title, specs, members string) {
	isBundle := mode == "bundle" || mode == "composition"
	defaultTitle := "Термос из нержавеющей стали 500 мл"
	defaultMembers := "N/A (single product)"
	if isBundle {
		defaultTitle = "Набор кистей для макияжа + органайзер"
		defaultMembers = "Кисть × 5 шт., Органайзер × 1 шт."
	}
	title = firstNonBlank(req.SampleTitle, req.ProductTitle, defaultTitle)
	specs = firstNonBlank(req.SampleSpecs, req.SaleQuantity, "Ozon 3:4, ru-RU")
	members = firstNonBlank(req.SampleMembers, defaultMembers)
	return title, specs, members
}

func firstNonBlank(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
