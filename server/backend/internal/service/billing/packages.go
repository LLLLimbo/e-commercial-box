package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

// CreatePackage creates a permanent quota package.
func (s *Service) CreatePackage(ctx context.Context, req CreatePackageRequest) (Package, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 64 {
		return Package{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "package name is required (max 64 chars)")
	}
	if req.DisplayPriceCents < 0 || req.QuotaAmount <= 0 {
		return Package{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid price or quotaAmount")
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" {
		return Package{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "status must be active or inactive")
	}
	now := s.now()
	var pkg Package
	err := s.db.Pool().QueryRow(ctx, `
		INSERT INTO packages (name, display_price_cents, quota_amount, status, sort_order, remark, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
		RETURNING id::text, name, display_price_cents, quota_amount, status, sort_order, remark, created_at, updated_at
	`, name, req.DisplayPriceCents, req.QuotaAmount, status, req.SortOrder, strings.TrimSpace(req.Remark), now).Scan(
		&pkg.ID, &pkg.Name, &pkg.DisplayPriceCents, &pkg.QuotaAmount, &pkg.Status, &pkg.SortOrder, &pkg.Remark, &pkg.CreatedAt, &pkg.UpdatedAt,
	)
	return pkg, err
}

// UpdatePackage updates mutable fields of an existing package.
func (s *Service) UpdatePackage(ctx context.Context, id string, req UpdatePackageRequest) (Package, error) {
	pkg, err := s.GetPackage(ctx, id)
	if err != nil {
		return Package{}, err
	}
	if req.Name != nil {
		pkg.Name = strings.TrimSpace(*req.Name)
	}
	if req.DisplayPriceCents != nil {
		pkg.DisplayPriceCents = *req.DisplayPriceCents
	}
	if req.QuotaAmount != nil {
		pkg.QuotaAmount = *req.QuotaAmount
	}
	if req.Status != nil {
		pkg.Status = strings.TrimSpace(*req.Status)
	}
	if req.SortOrder != nil {
		pkg.SortOrder = *req.SortOrder
	}
	if req.Remark != nil {
		pkg.Remark = strings.TrimSpace(*req.Remark)
	}
	if err := validatePackageFields(pkg); err != nil {
		return Package{}, err
	}
	err = s.db.Pool().QueryRow(ctx, `
		UPDATE packages
		SET name = $1, display_price_cents = $2, quota_amount = $3, status = $4, sort_order = $5, remark = $6, updated_at = $7
		WHERE id = $8
		RETURNING id::text, name, display_price_cents, quota_amount, status, sort_order, remark, created_at, updated_at
	`, pkg.Name, pkg.DisplayPriceCents, pkg.QuotaAmount, pkg.Status, pkg.SortOrder, pkg.Remark, s.now(), id).Scan(
		&pkg.ID, &pkg.Name, &pkg.DisplayPriceCents, &pkg.QuotaAmount, &pkg.Status, &pkg.SortOrder, &pkg.Remark, &pkg.CreatedAt, &pkg.UpdatedAt,
	)
	return pkg, err
}

// GetPackage returns a single package by ID.
func (s *Service) GetPackage(ctx context.Context, id string) (Package, error) {
	var pkg Package
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, name, display_price_cents, quota_amount, status, sort_order, remark, created_at, updated_at
		FROM packages WHERE id = $1
	`, id).Scan(
		&pkg.ID, &pkg.Name, &pkg.DisplayPriceCents, &pkg.QuotaAmount, &pkg.Status, &pkg.SortOrder, &pkg.Remark, &pkg.CreatedAt, &pkg.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Package{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "package not found")
	}
	return pkg, err
}

// ListPackages returns all packages ordered by sort_order and creation time.
func (s *Service) ListPackages(ctx context.Context) ([]Package, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT id::text, name, display_price_cents, quota_amount, status, sort_order, remark, created_at, updated_at
		FROM packages
		ORDER BY sort_order ASC, created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}
	defer rows.Close()

	out := make([]Package, 0)
	for rows.Next() {
		var pkg Package
		if err := rows.Scan(
			&pkg.ID, &pkg.Name, &pkg.DisplayPriceCents, &pkg.QuotaAmount, &pkg.Status, &pkg.SortOrder, &pkg.Remark, &pkg.CreatedAt, &pkg.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, pkg)
	}
	return out, rows.Err()
}

// DeletePackage deletes a package if no redemption batches reference it.
func (s *Service) DeletePackage(ctx context.Context, id string) error {
	var inUse bool
	if err := s.db.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM redemption_batches WHERE package_id = $1)`, id).Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return domain.NewError(domain.CodeConflict, http.StatusConflict, "package has associated redemption batches; deactivate it instead")
	}
	tag, err := s.db.Pool().Exec(ctx, `DELETE FROM packages WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "package not found")
	}
	return nil
}

func validatePackageFields(pkg Package) error {
	if pkg.Name == "" || len(pkg.Name) > 64 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid package name")
	}
	if pkg.DisplayPriceCents < 0 || pkg.QuotaAmount <= 0 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid price or quotaAmount")
	}
	if pkg.Status != "active" && pkg.Status != "inactive" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid package status")
	}
	return nil
}
