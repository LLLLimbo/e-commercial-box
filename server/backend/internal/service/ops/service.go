package ops

import (
	"errors"
	"time"

	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

// Service manages announcements, dual-platform app releases, and WeChat support groups.
type Service struct {
	db      *pg.DB
	storage storage.ObjectStorage
	nowFn   func() time.Time
}

// NewService constructs an ops Service. storage may be nil only if QR upload/presign is unused.
func NewService(db *pg.DB, objStorage storage.ObjectStorage) (*Service, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	return &Service{
		db:      db,
		storage: objStorage,
		nowFn:   func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetClock overrides the internal clock for deterministic testing.
func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.nowFn = fn
	}
}

func (s *Service) now() time.Time {
	return s.nowFn().UTC()
}
