package ozon

import (
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

func resolveProjectName(name, title string) string {
	out := strings.TrimSpace(name)
	if out == "" {
		out = strings.TrimSpace(title)
	}
	if out == "" {
		out = "Ozon 商品项目"
	}
	if runes := []rune(out); len(runes) > 120 {
		return string(runes[:120])
	}
	return out
}

func validateCountsAndProduct(hero, detail int, prod OzonProduct) error {
	if hero < 0 || hero > 10 || detail < 0 || detail > 20 || hero+detail < 1 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "heroCount (0..10) + detailCount (0..20) must be >= 1")
	}
	if len([]rune(prod.Title)) > 2000 || len([]rune(prod.Attributes)) > 12000 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "product title or attributes exceed max length")
	}
	if prod.Composition != nil {
		if prod.Composition.Kind == "multipack" && len(prod.Composition.Members) != 1 {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "multipack must have exactly 1 member")
		}
		if prod.Composition.Kind == "bundle" && len(prod.Composition.Members) < 2 {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "bundle must have at least 2 members")
		}
		if !CompatibleOzonSaleQuantity(prod.SaleQuantity, prod.Composition) {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "saleQuantity conflicts with composition")
		}
	}
	return nil
}

func applyProjectPatch(p *ProjectRow, in UpdateProjectInput) {
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.OzonProduct != nil {
		p.OzonProduct = *in.OzonProduct
	}
	if in.OzonReferences != nil {
		p.OzonReferences = in.OzonReferences
	}
	if in.UserDirection != nil {
		p.UserDirection = strings.TrimSpace(*in.UserDirection)
	}
	if in.HeroCount != nil {
		p.HeroCount = *in.HeroCount
	}
	if in.DetailCount != nil {
		p.DetailCount = *in.DetailCount
	}
	if in.AdvancedMode != nil {
		p.AdvancedMode = *in.AdvancedMode
	}
}

func extFromFileOrMime(fileName, mime string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	if ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "webp" {
		return ext
	}
	switch strings.ToLower(mime) {
	case "image/jpeg":
		return "jpg"
	case "image/webp":
		return "webp"
	default:
		return "png"
	}
}

func calcRemainingDays(now, expiresAt time.Time) int {
	if !now.Before(expiresAt) {
		return 0
	}
	return int(math.Ceil(expiresAt.Sub(now).Hours() / 24.0))
}
