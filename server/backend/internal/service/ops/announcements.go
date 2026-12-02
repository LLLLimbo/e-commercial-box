package ops

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

// CreateAnnouncement creates a new operational announcement.
func (s *Service) CreateAnnouncement(ctx context.Context, req CreateAnnouncementRequest) (Announcement, error) {
	a := Announcement{
		Title:       strings.TrimSpace(req.Title),
		BodyMD:      strings.TrimSpace(req.BodyMD),
		Level:       defaultVal(req.Level, "info"),
		DisplayMode: defaultVal(req.DisplayMode, "banner"),
		IsPinned:    req.IsPinned,
		StartsAt:    req.StartsAt.UTC(),
		EndsAt:      req.EndsAt.UTC(),
		Status:      defaultVal(req.Status, "published"),
	}
	if err := validateAnnouncement(a); err != nil {
		return Announcement{}, err
	}
	err := s.db.Pool().QueryRow(ctx, `
		INSERT INTO announcements (title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
	`, a.Title, a.BodyMD, a.Level, a.DisplayMode, a.IsPinned, a.StartsAt, a.EndsAt, a.Status, s.now()).Scan(
		&a.ID, &a.Title, &a.BodyMD, &a.Level, &a.DisplayMode, &a.IsPinned, &a.StartsAt, &a.EndsAt, &a.Status, &a.CreatedAt,
	)
	return a, err
}

// UpdateAnnouncement edits an existing announcement.
func (s *Service) UpdateAnnouncement(ctx context.Context, id string, req UpdateAnnouncementRequest) (Announcement, error) {
	a, err := s.GetAnnouncement(ctx, id)
	if err != nil {
		return Announcement{}, err
	}
	applyAnnouncementPatch(&a, req)
	if err := validateAnnouncement(a); err != nil {
		return Announcement{}, err
	}
	err = s.db.Pool().QueryRow(ctx, `
		UPDATE announcements
		SET title = $1, body_md = $2, level = $3, display_mode = $4, is_pinned = $5, starts_at = $6, ends_at = $7, status = $8
		WHERE id = $9
		RETURNING id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
	`, a.Title, a.BodyMD, a.Level, a.DisplayMode, a.IsPinned, a.StartsAt, a.EndsAt, a.Status, id).Scan(
		&a.ID, &a.Title, &a.BodyMD, &a.Level, &a.DisplayMode, &a.IsPinned, &a.StartsAt, &a.EndsAt, &a.Status, &a.CreatedAt,
	)
	return a, err
}

// DeleteAnnouncement removes an announcement.
func (s *Service) DeleteAnnouncement(ctx context.Context, id string) error {
	tag, err := s.db.Pool().Exec(ctx, `DELETE FROM announcements WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "announcement not found")
	}
	return nil
}

func applyAnnouncementPatch(a *Announcement, req UpdateAnnouncementRequest) {
	if req.Title != nil {
		a.Title = strings.TrimSpace(*req.Title)
	}
	if req.BodyMD != nil {
		a.BodyMD = strings.TrimSpace(*req.BodyMD)
	}
	if req.Level != nil {
		a.Level = strings.TrimSpace(*req.Level)
	}
	if req.DisplayMode != nil {
		a.DisplayMode = strings.TrimSpace(*req.DisplayMode)
	}
	if req.IsPinned != nil {
		a.IsPinned = *req.IsPinned
	}
	if req.StartsAt != nil {
		a.StartsAt = req.StartsAt.UTC()
	}
	if req.EndsAt != nil {
		a.EndsAt = req.EndsAt.UTC()
	}
	if req.Status != nil {
		a.Status = strings.TrimSpace(*req.Status)
	}
}

func validateAnnouncement(a Announcement) error {
	if a.Title == "" || len(a.Title) > 160 || a.BodyMD == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "title and bodyMd are required")
	}
	if a.Level != "info" && a.Level != "warning" && a.Level != "urgent" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid announcement level")
	}
	if a.DisplayMode != "banner" && a.DisplayMode != "modal" && a.DisplayMode != "inbox" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid displayMode")
	}
	if a.Status != "draft" && a.Status != "published" && a.Status != "offline" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid status")
	}
	if a.EndsAt.Before(a.StartsAt) {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "endsAt must be after startsAt")
	}
	return nil
}

// GetAnnouncement retrieves an announcement by ID.
func (s *Service) GetAnnouncement(ctx context.Context, id string) (Announcement, error) {
	var a Announcement
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
		FROM announcements WHERE id = $1
	`, id).Scan(&a.ID, &a.Title, &a.BodyMD, &a.Level, &a.DisplayMode, &a.IsPinned, &a.StartsAt, &a.EndsAt, &a.Status, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Announcement{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "announcement not found")
	}
	return a, err
}

func defaultVal(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}
