package ops

import "context"

// ListAnnouncements returns all announcements for admin management.
func (s *Service) ListAnnouncements(ctx context.Context) ([]Announcement, error) {
	return s.queryAnnouncements(ctx, `
		SELECT id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
		FROM announcements
		ORDER BY is_pinned DESC, created_at DESC
	`)
}

// ListAnnouncementsPage returns paginated announcements for admin console tables.
func (s *Service) ListAnnouncementsPage(ctx context.Context, page, pageSize int) (AnnouncementPage, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM announcements`).Scan(&total); err != nil {
		return AnnouncementPage{}, err
	}
	items, err := s.queryAnnouncements(ctx, `
		SELECT id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
		FROM announcements
		ORDER BY is_pinned DESC, created_at DESC
		LIMIT $1 OFFSET $2
	`, pageSize, offset)
	if err != nil {
		return AnnouncementPage{}, err
	}
	return AnnouncementPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

// ListActiveAnnouncements returns currently published and within-window announcements for desktop clients.
func (s *Service) ListActiveAnnouncements(ctx context.Context) ([]Announcement, error) {
	now := s.now()
	return s.queryAnnouncements(ctx, `
		SELECT id::text, title, body_md, level, display_mode, is_pinned, starts_at, ends_at, status, created_at
		FROM announcements
		WHERE status = 'published' AND starts_at <= $1 AND ends_at >= $1
		ORDER BY is_pinned DESC, created_at DESC
	`, now)
}

func (s *Service) queryAnnouncements(ctx context.Context, query string, args ...any) ([]Announcement, error) {
	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Announcement, 0)
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(&a.ID, &a.Title, &a.BodyMD, &a.Level, &a.DisplayMode, &a.IsPinned, &a.StartsAt, &a.EndsAt, &a.Status, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
