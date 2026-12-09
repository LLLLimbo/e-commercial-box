package ozon

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo provides PostgreSQL persistence for Ozon projects, assets, sections, runs, and internal prompts.
type Repo struct {
	pool *pgxpool.Pool
}

// NewRepo creates an Ozon PostgreSQL repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// EnsurePromptTemplatesSeeded inserts or upgrades untouched built-in Rule V14 templates in prompt_templates.
func (r *Repo) EnsurePromptTemplatesSeeded(ctx context.Context) error {
	defaults := DefaultPromptTemplates()
	for k, content := range defaults {
		_, err := r.pool.Exec(ctx,
			`INSERT INTO prompt_templates (key, content, default_content, version, updated_at)
			 VALUES ($1, $2, $2, 1, now())
			 ON CONFLICT (key) DO UPDATE SET
				content = CASE
					WHEN prompt_templates.content = prompt_templates.default_content
					  OR prompt_templates.updated_by IS NULL
					THEN EXCLUDED.default_content
					ELSE prompt_templates.content
				END,
				default_content = EXCLUDED.default_content
			 WHERE prompt_templates.default_content <> EXCLUDED.default_content`,
			k, content,
		)
		if err != nil {
			return fmt.Errorf("seed prompt template %s: %w", k, err)
		}
	}
	return nil
}

// LoadPromptTemplates loads active prompt templates from PostgreSQL (falling back to defaults if empty).
func (r *Repo) LoadPromptTemplates(ctx context.Context) (map[string]string, error) {
	out := DefaultPromptTemplates()
	rows, err := r.pool.Query(ctx, `SELECT key, content FROM prompt_templates`)
	if err != nil {
		return nil, fmt.Errorf("load prompt templates: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, c string
		if err := rows.Scan(&k, &c); err != nil {
			return nil, err
		}
		if c != "" {
			out[k] = c
		}
	}
	return out, rows.Err()
}
