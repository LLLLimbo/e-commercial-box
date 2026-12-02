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

// EnsurePromptTemplatesSeeded inserts all 7 default Rule V13 templates if not already present.
func (r *Repo) EnsurePromptTemplatesSeeded(ctx context.Context) error {
	defaults := DefaultPromptTemplates()
	for k, content := range defaults {
		_, err := r.pool.Exec(ctx,
			`INSERT INTO prompt_templates (key, content, default_content, version)
			 VALUES ($1, $2, $2, 1)
			 ON CONFLICT (key) DO NOTHING`,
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
