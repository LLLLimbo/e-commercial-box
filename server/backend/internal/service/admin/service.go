package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/store/pg"
)

const defaultAdminTokenTTL = 8 * time.Hour

type adminTokenPayload struct {
	Sub      string `json:"sub"`
	Username string `json:"usr"`
	Role     string `json:"role"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

// UserSuspensionSyncer propagates admin ban/unban decisions to an external SSO provider.
type UserSuspensionSyncer interface {
	SyncUserSuspended(ctx context.Context, logtoSub string, suspended bool) error
}

// Service implements admin authentication, RBAC, audit logging, and operational controls.
type Service struct {
	db               *pg.DB
	billing          *billing.Service
	metrics          ProviderRuntimeMetrics
	suspensionSyncer UserSuspensionSyncer
	adminSecret      []byte
	aesKey           []byte
	tokenTTL         time.Duration
	nowFn            func() time.Time
}

// NewService constructs an admin Service.
func NewService(db *pg.DB, billingSvc *billing.Service, authCfg config.AuthConfig, cryptoCfg config.CryptoConfig) (*Service, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	if len(authCfg.AdminJWTSecret) < 16 {
		return nil, errors.New("ADMIN_JWT_SECRET must be at least 16 characters")
	}
	if len(cryptoCfg.AESGCMKey) != 32 {
		return nil, errors.New("AES_GCM_KEY must be 32 bytes")
	}
	return &Service{
		db:          db,
		billing:     billingSvc,
		adminSecret: []byte(authCfg.AdminJWTSecret),
		aesKey:      append([]byte(nil), cryptoCfg.AESGCMKey...),
		tokenTTL:    defaultAdminTokenTTL,
		nowFn:       func() time.Time { return time.Now().UTC() },
	}, nil
}

// WithProviderMetrics attaches runtime router circuit & health metrics to the admin service.
func (s *Service) WithProviderMetrics(m ProviderRuntimeMetrics) *Service {
	s.metrics = m
	return s
}

// WithSuspensionSyncer attaches an optional external SSO suspension sync hook.
func (s *Service) WithSuspensionSyncer(syncer UserSuspensionSyncer) *Service {
	s.suspensionSyncer = syncer
	return s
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

// EnsureAdmin seeds or updates an admin account with an Argon2id password hash.
func (s *Service) EnsureAdmin(ctx context.Context, username, password, role string) (AdminProfile, error) {
	u := strings.TrimSpace(username)
	if u == "" || password == "" {
		return AdminProfile{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "username and password are required")
	}
	if strings.TrimSpace(role) == "" {
		role = "super_admin"
	}
	pwHash, err := auth.HashPassword(password)
	if err != nil {
		return AdminProfile{}, err
	}
	var p AdminProfile
	err = s.db.Pool().QueryRow(ctx, `
		INSERT INTO admins (username, password_hash, role, enabled, created_at)
		VALUES ($1, $2, $3, true, $4)
		ON CONFLICT (username) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = EXCLUDED.role, enabled = true
		RETURNING id::text, username, role, enabled
	`, u, pwHash, role, s.now()).Scan(&p.ID, &p.Username, &p.Role, &p.Enabled)
	return p, err
}

// Login authenticates an admin operator and issues an Admin JWT.
func (s *Service) Login(ctx context.Context, req AdminLoginRequest) (AdminLoginResponse, error) {
	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		return AdminLoginResponse{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "username and password are required")
	}
	var p AdminProfile
	var pwHash string
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, username, password_hash, role, enabled FROM admins WHERE username = $1
	`, username).Scan(&p.ID, &p.Username, &pwHash, &p.Role, &p.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminLoginResponse{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "用户名或密码错误")
	}
	if err != nil {
		return AdminLoginResponse{}, err
	}
	if !p.Enabled {
		return AdminLoginResponse{}, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "管理员账号已禁用")
	}
	ok, err := auth.VerifyPassword(req.Password, pwHash)
	if err != nil || !ok {
		return AdminLoginResponse{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "用户名或密码错误")
	}

	now := s.now()
	exp := now.Add(s.tokenTTL)
	token, err := auth.SignHS256JWT(s.adminSecret, adminTokenPayload{
		Sub: p.ID, Username: p.Username, Role: p.Role, Iat: now.Unix(), Exp: exp.Unix(),
	})
	if err != nil {
		return AdminLoginResponse{}, err
	}
	return AdminLoginResponse{AccessToken: token, ExpiresAt: exp, Admin: p}, nil
}

// VerifyAdminToken implements middleware.AdminTokenVerifier and checks active admin status.
func (s *Service) VerifyAdminToken(ctx context.Context, token string) (middleware.AdminClaims, error) {
	var payload adminTokenPayload
	if err := auth.VerifyHS256JWT(s.adminSecret, token, s.now(), &payload); err != nil {
		return middleware.AdminClaims{}, err
	}
	if payload.Sub == "" || payload.Role == "" {
		return middleware.AdminClaims{}, errors.New("missing admin claims")
	}
	var enabled bool
	err := s.db.Pool().QueryRow(ctx, `SELECT enabled FROM admins WHERE id = $1`, payload.Sub).Scan(&enabled)
	if err != nil || !enabled {
		return middleware.AdminClaims{}, errors.New("admin account disabled or missing")
	}
	return middleware.AdminClaims{AdminID: payload.Sub, Username: payload.Username, Role: payload.Role}, nil
}

// RecordAudit writes an immutable entry to admin_audit_logs.
func (s *Service) RecordAudit(ctx context.Context, adminID, action, targetType, targetID string, detail map[string]any) error {
	return writeAuditTx(ctx, s.db.Pool(), s.now(), adminID, action, targetType, targetID, detail)
}

func writeAuditTx(ctx context.Context, q pg.Querier, now time.Time, adminID, action, targetType, targetID string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	detailBytes, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO admin_audit_logs (admin_id, action, target_type, target_id, detail, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
	`, adminID, action, targetType, targetID, string(detailBytes), now)
	return err
}
