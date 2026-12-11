package auth

import (
	"crypto/subtle"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
)

type smsRecord struct {
	id         string
	phone      string
	purpose    domain.SMSPurpose
	codeHash   string
	clientIP   string
	attempts   int
	expiresAt  time.Time
	consumedAt *time.Time
	createdAt  time.Time
}

type smsMemoryStore struct {
	mu      sync.Mutex
	records []*smsRecord
}

func newSMSMemoryStore() *smsMemoryStore {
	return &smsMemoryStore{}
}

func (s *smsMemoryStore) CheckRateLimits(phone, clientIP string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)

	var lastPhoneAt time.Time
	phoneDaily := 0
	ipHourly := 0
	dayCutoff := now.Add(-24 * time.Hour)
	hourCutoff := now.Add(-1 * time.Hour)

	for _, r := range s.records {
		if r.phone == phone {
			if r.createdAt.After(lastPhoneAt) {
				lastPhoneAt = r.createdAt
			}
			if !r.createdAt.Before(dayCutoff) {
				phoneDaily++
			}
		}
		if r.clientIP == clientIP && !r.createdAt.Before(hourCutoff) {
			ipHourly++
		}
	}
	if !lastPhoneAt.IsZero() && now.Sub(lastPhoneAt) < smsCooldown {
		return domain.ErrSMSRateLimited("请60秒后再试")
	}
	if phoneDaily >= smsMaxPhoneDaily {
		return domain.ErrSMSRateLimited("该手机号今日短信发送次数已达上限")
	}
	if ipHourly >= smsMaxIPHourly {
		return domain.ErrSMSRateLimited("当前IP请求短信过于频繁，请稍后再试")
	}
	return nil
}

func (s *smsMemoryStore) Save(phone string, purpose domain.SMSPurpose, codeHash, clientIP string, expiresAt, now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)

	id := uuid.NewString()
	s.records = append(s.records, &smsRecord{
		id:        id,
		phone:     phone,
		purpose:   purpose,
		codeHash:  codeHash,
		clientIP:  clientIP,
		expiresAt: expiresAt,
		createdAt: now,
	})
	return id
}

func (s *smsMemoryStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.records {
		if r.id == id {
			s.records = append(s.records[:i], s.records[i+1:]...)
			return
		}
	}
}

func (s *smsMemoryStore) VerifyAndConsume(phone string, purpose domain.SMSPurpose, expectedHash string, maxAttempts int, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.latestUnconsumedLocked(phone, purpose)
	if rec == nil {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "请先获取短信验证码")
	}
	if !now.Before(rec.expiresAt) || rec.attempts >= maxAttempts {
		t := now
		rec.consumedAt = &t
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码已过期或失效，请重新获取")
	}
	if subtle.ConstantTimeCompare([]byte(rec.codeHash), []byte(expectedHash)) != 1 {
		rec.attempts++
		if rec.attempts >= maxAttempts {
			t := now
			rec.consumedAt = &t
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码连续错误次数过多已作废，请重新获取")
		}
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "短信验证码错误")
	}
	t := now
	rec.consumedAt = &t
	return nil
}

func (s *smsMemoryStore) latestUnconsumedLocked(phone string, purpose domain.SMSPurpose) *smsRecord {
	var best *smsRecord
	for _, r := range s.records {
		if r.phone == phone && r.purpose == purpose && r.consumedAt == nil {
			if best == nil || !r.createdAt.Before(best.createdAt) {
				best = r
			}
		}
	}
	return best
}

func (s *smsMemoryStore) pruneLocked(now time.Time) {
	cutoff := now.Add(-24 * time.Hour)
	kept := s.records[:0]
	for _, r := range s.records {
		if !r.createdAt.Before(cutoff) {
			kept = append(kept, r)
		}
	}
	s.records = kept
}
