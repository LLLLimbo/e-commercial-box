package ops

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

// CreateSupportGroup creates a WeChat support group entry.
func (s *Service) CreateSupportGroup(ctx context.Context, req CreateSupportGroupRequest) (SupportGroup, error) {
	enabled := req.Enabled == nil || *req.Enabled
	g := SupportGroup{
		Name:        strings.TrimSpace(req.Name),
		Tag:         strings.TrimSpace(req.Tag),
		Description: strings.TrimSpace(req.Description),
		JoinStatus:  cmp.Or(strings.TrimSpace(req.JoinStatus), "open"),
		QRObjectKey: strings.TrimSpace(req.QRObjectKey),
		QRPublicURL: strings.TrimSpace(req.QRPublicURL),
		SortOrder:   req.SortOrder,
		Enabled:     enabled,
	}
	if err := validateSupportGroup(g); err != nil {
		return SupportGroup{}, err
	}
	err := s.db.Pool().QueryRow(ctx, `
		INSERT INTO support_groups (name, tag, description, join_status, qr_object_key, qr_public_url, sort_order, enabled, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, name, tag, description, join_status, qr_object_key, qr_public_url, sort_order, enabled, updated_at
	`, g.Name, g.Tag, g.Description, g.JoinStatus, g.QRObjectKey, g.QRPublicURL, g.SortOrder, g.Enabled, s.now()).Scan(
		&g.ID, &g.Name, &g.Tag, &g.Description, &g.JoinStatus, &g.QRObjectKey, &g.QRPublicURL, &g.SortOrder, &g.Enabled, &g.UpdatedAt,
	)
	return g, err
}

// UpdateSupportGroup updates an existing WeChat support group.
func (s *Service) UpdateSupportGroup(ctx context.Context, id string, req UpdateSupportGroupRequest) (SupportGroup, error) {
	g, err := s.GetSupportGroup(ctx, id)
	if err != nil {
		return SupportGroup{}, err
	}
	applySupportGroupPatch(&g, req)
	if err := validateSupportGroup(g); err != nil {
		return SupportGroup{}, err
	}
	err = s.db.Pool().QueryRow(ctx, `
		UPDATE support_groups
		SET name = $1, tag = $2, description = $3, join_status = $4, qr_object_key = $5, qr_public_url = $6, sort_order = $7, enabled = $8, updated_at = $9
		WHERE id = $10
		RETURNING id::text, name, tag, description, join_status, qr_object_key, qr_public_url, sort_order, enabled, updated_at
	`, g.Name, g.Tag, g.Description, g.JoinStatus, g.QRObjectKey, g.QRPublicURL, g.SortOrder, g.Enabled, s.now(), id).Scan(
		&g.ID, &g.Name, &g.Tag, &g.Description, &g.JoinStatus, &g.QRObjectKey, &g.QRPublicURL, &g.SortOrder, &g.Enabled, &g.UpdatedAt,
	)
	return g, err
}

// GetSupportGroup retrieves a support group by ID.
func (s *Service) GetSupportGroup(ctx context.Context, id string) (SupportGroup, error) {
	var g SupportGroup
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, name, tag, description, join_status, qr_object_key, qr_public_url, sort_order, enabled, updated_at
		FROM support_groups WHERE id = $1
	`, id).Scan(&g.ID, &g.Name, &g.Tag, &g.Description, &g.JoinStatus, &g.QRObjectKey, &g.QRPublicURL, &g.SortOrder, &g.Enabled, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupportGroup{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "support group not found")
	}
	return g, err
}

// DeleteSupportGroup deletes a support group by ID.
func (s *Service) DeleteSupportGroup(ctx context.Context, id string) error {
	tag, err := s.db.Pool().Exec(ctx, `DELETE FROM support_groups WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "support group not found")
	}
	return nil
}

func applySupportGroupPatch(g *SupportGroup, req UpdateSupportGroupRequest) {
	if req.Name != nil {
		g.Name = strings.TrimSpace(*req.Name)
	}
	if req.Tag != nil {
		g.Tag = strings.TrimSpace(*req.Tag)
	}
	if req.Description != nil {
		g.Description = strings.TrimSpace(*req.Description)
	}
	if req.JoinStatus != nil {
		g.JoinStatus = strings.TrimSpace(*req.JoinStatus)
	}
	if req.QRObjectKey != nil {
		g.QRObjectKey = strings.TrimSpace(*req.QRObjectKey)
	}
	if req.QRPublicURL != nil {
		g.QRPublicURL = strings.TrimSpace(*req.QRPublicURL)
	}
	if req.SortOrder != nil {
		g.SortOrder = *req.SortOrder
	}
	if req.Enabled != nil {
		g.Enabled = *req.Enabled
	}
}

func validateSupportGroup(g SupportGroup) error {
	if g.Name == "" || len(g.Name) > 64 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "support group name is required (max 64 chars)")
	}
	if g.JoinStatus != "open" && g.JoinStatus != "full" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "joinStatus must be open or full")
	}
	if g.QRObjectKey == "" || g.QRPublicURL == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "qrObjectKey and qrPublicUrl are required")
	}
	return nil
}
