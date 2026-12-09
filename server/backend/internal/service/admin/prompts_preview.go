package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/ozon"
)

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
	renderedTpl := s.renderPreviewTemplate(ctx, key, mode, tplContent)
	sections := []PromptPreviewSection{
		{Title: "System Template (" + key + ")", Content: renderedTpl},
		{Title: "Ozon Rule V14 Context (" + mode + ")", Content: fmt.Sprintf("Platform: Ozon (ru-RU, 3:4, Rule V%d)\nTitle: %s\nSpecs: %s\nMembers: %s", ozon.OzonRuleVersion, title, specs, members)},
	}
	assembled := fmt.Sprintf("[ADMIN PREVIEW | key=%s | v%d | mode=%s | Rule V%d]\n%s\n\n%s", key, version, mode, ozon.OzonRuleVersion, sections[0].Content, sections[1].Content)
	return PromptPreviewResponse{
		Key: key, Version: version, AssembledPrompt: assembled, Sections: sections, Warnings: []string{},
	}, nil
}

func (s *Service) renderPreviewTemplate(ctx context.Context, key, mode, tplContent string) string {
	if mode != "composition" {
		return tplContent
	}
	tplMap, err := s.loadTemplateMap(ctx)
	if err != nil {
		return tplContent
	}
	tplMap[key] = tplContent
	compiled := ozon.CompileOzonRules(tplMap, true)
	sections := map[string]string{
		"grounding": compiled.Grounding, "analysis": compiled.Analysis,
		"planning": compiled.Planning, "direction": compiled.Direction,
		"image": compiled.Image, "review": compiled.Review,
	}
	if val, ok := sections[key]; ok {
		return val
	}
	return tplContent
}

func (s *Service) loadTemplateMap(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.Pool().Query(ctx, `SELECT key, content FROM prompt_templates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := ozon.DefaultPromptTemplates()
	for rows.Next() {
		var k, c string
		if err := rows.Scan(&k, &c); err == nil && c != "" {
			out[k] = c
		}
	}
	return out, rows.Err()
}

func buildSampleContext(mode string, req PromptPreviewRequest) (title, specs, members string) {
	isBundle := mode == "bundle" || mode == "composition"
	defaultTitle := "Термос из нержавеющей стали 500 мл"
	defaultMembers := "N/A (single product)"
	if isBundle {
		defaultTitle = "Набор кистей для макияжа + органайзер"
		defaultMembers = "Кисть — 5 шт., Органайзер — 1 шт."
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
