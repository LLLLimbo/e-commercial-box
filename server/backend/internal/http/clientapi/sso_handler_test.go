package clientapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	httpapi "e-commercial-box/server/backend/internal/http"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/auth"
)

type stubMgmt struct {
	mu    sync.Mutex
	users map[string]auth.LogtoUser
	pws   map[string]string
}

func (m *stubMgmt) GetUser(_ context.Context, sub string) (auth.LogtoUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.users[sub], nil
}
func (m *stubMgmt) FindUserByPhone(_ context.Context, phone string) (*auth.LogtoUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if u.PrimaryPhone == phone {
			cp := u
			return &cp, nil
		}
	}
	return nil, nil
}
func (m *stubMgmt) VerifyPassword(_ context.Context, sub, pw string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pws[sub] == pw, nil
}
func (m *stubMgmt) UpdatePassword(_ context.Context, sub, pw string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[sub]
	u.HasPassword = true
	m.users[sub] = u
	m.pws[sub] = pw
	return nil
}
func (m *stubMgmt) SetSuspended(_ context.Context, sub string, suspended bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[sub]
	u.IsSuspended = suspended
	m.users[sub] = u
	return nil
}
func (m *stubMgmt) CreateUser(_ context.Context, req auth.CreateLogtoUserRequest) (auth.LogtoUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := auth.LogtoUser{ID: "sub-" + req.PrimaryPhone, PrimaryPhone: req.PrimaryPhone, HasPassword: req.PasswordDigest != ""}
	m.users[u.ID] = u
	return u, nil
}

type stubVerifier struct{ key *ecdsa.PublicKey }

func (v stubVerifier) Verify(_ context.Context, raw string) (auth.LogtoClaims, error) {
	mc := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, mc, func(_ *jwt.Token) (any, error) { return v.key, nil }, jwt.WithValidMethods([]string{"ES384"}))
	if err != nil {
		return auth.LogtoClaims{}, err
	}
	sub, _ := mc.GetSubject()
	return auth.LogtoClaims{Sub: sub}, nil
}

func TestLogtoSSOHTTPEndpointsAndLegacyRetirement(t *testing.T) {
	db, _ := openClientTestDeps(t)
	defer db.Close()

	key, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	sub := "http-sso-sub-1"
	phone := "13900880001"
	ctx := context.Background()
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1 OR logto_sub = $2`, phone, sub)
	defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1 OR logto_sub = $2`, phone, sub) }()

	logtoCfg := config.LogtoConfig{
		Enabled:           true,
		Endpoint:          "https://prod.example.logto.app",
		Issuer:            "https://prod.example.logto.app/oidc",
		JWKSURL:           "https://prod.example.logto.app/oidc/jwks",
		DesktopClientID:   "desktop-1",
		AllowedClientIDs:  []string{"desktop-1"},
		WebhookSigningKey: "webhook-secret-xyz",
		RedirectPorts:     []int{41731, 41732},
		LegacyAuthEnabled: false,
	}
	mgmt := &stubMgmt{
		users: map[string]auth.LogtoUser{sub: {ID: sub, PrimaryPhone: "86" + phone, HasPassword: false}},
		pws:   map[string]string{},
	}
	svc, err := auth.NewService(db, config.AuthConfig{
		JWTSecret: "legacy-jwt-secret-16b", AccessTokenTTL: time.Hour, RefreshTokenTTL: 24 * time.Hour,
	}, config.SMSConfig{}, auth.NewAliyunSMSClient(config.SMSConfig{}, true))
	if err != nil {
		t.Fatal(err)
	}
	svc.WithLogto(logtoCfg, stubVerifier{key: &key.PublicKey}, mgmt)

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Mode: gin.TestMode, DB: db,
		MountClientRoutes: func(rg *gin.RouterGroup) {
			NewAuthHandler(svc).RegisterRoutes(rg, middleware.JWTAuth(svc))
		},
	})

	// 1. /auth/config returns public Free-Plan id_token config (no secrets!)
	w := doJSONReq(t, router, http.MethodGet, "/api/v1/auth/config", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("config expected 200, got %d: %s", w.Code, w.Body.String())
	}
	cfgData := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	if cfgData["provider"] != "logto" || cfgData["tokenUse"] != "id_token" || cfgData["legacyAuthEnabled"] != false {
		t.Fatalf("unexpected auth config: %+v", cfgData)
	}

	// 2. Legacy routes return 410 LEGACY_AUTH_DISABLED
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/register", "/api/v1/auth/sms/send", "/api/v1/auth/refresh", "/api/v1/auth/password/reset"} {
		lw := doJSONReq(t, router, http.MethodPost, path, map[string]any{}, nil)
		if lw.Code != http.StatusGone || decodeEnvelope(t, lw.Body.Bytes())["code"] != domain.CodeLegacyAuthDisabled {
			t.Fatalf("%s expected 410 LEGACY_AUTH_DISABLED, got %d: %s", path, lw.Code, lw.Body.String())
		}
	}

	// 3. Sign ES384 token, verify /auth/me auto-provisions with hasPassword=false
	tok := jwt.NewWithClaims(jwt.SigningMethodES384, jwt.MapClaims{"sub": sub, "exp": time.Now().Add(time.Hour).Unix()})
	signed, _ := tok.SignedString(key)
	headers := map[string]string{"Authorization": "Bearer " + signed}

	// Legacy HS256 JWT must be rejected when LegacyAuthEnabled=false
	hsTok, _ := auth.SignHS256JWT([]byte("legacy-jwt-secret-16b"), map[string]any{"sub": "x", "sid": "y", "exp": time.Now().Add(time.Hour).Unix()})
	if hw := doJSONReq(t, router, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{"Authorization": "Bearer " + hsTok}); hw.Code != http.StatusUnauthorized {
		t.Fatalf("expected legacy HS256 rejected with 401, got %d", hw.Code)
	}

	w = doJSONReq(t, router, http.MethodGet, "/api/v1/auth/me", nil, headers)
	if w.Code != http.StatusOK {
		t.Fatalf("me expected 200, got %d: %s", w.Code, w.Body.String())
	}
	me := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	if me["hasPassword"] != false || me["phone"] != phone || me["authProvider"] != "logto" {
		t.Fatalf("unexpected me payload: %+v", me)
	}

	// 4. First-time password set succeeds, repeat returns 409, then password change succeeds, then SSO logout succeeds.
	if sw := doJSONReq(t, router, http.MethodPost, "/api/v1/auth/password/set", map[string]any{"newPassword": "InitialPass1"}, headers); sw.Code != http.StatusOK {
		t.Fatalf("password/set expected 200, got %d: %s", sw.Code, sw.Body.String())
	}
	if sw2 := doJSONReq(t, router, http.MethodPost, "/api/v1/auth/password/set", map[string]any{"newPassword": "OtherPass2"}, headers); sw2.Code != http.StatusConflict {
		t.Fatalf("repeat password/set expected 409, got %d: %s", sw2.Code, sw2.Body.String())
	}
	if cw := doJSONReq(t, router, http.MethodPost, "/api/v1/auth/password/change", map[string]any{"oldPassword": "InitialPass1", "newPassword": "UpdatedPass2"}, headers); cw.Code != http.StatusOK {
		t.Fatalf("password/change expected 200, got %d: %s", cw.Code, cw.Body.String())
	}
	if ow := doJSONReq(t, router, http.MethodPost, "/api/v1/auth/logout", nil, headers); ow.Code != http.StatusOK {
		t.Fatalf("SSO logout expected 200, got %d: %s", ow.Code, ow.Body.String())
	}

	// 5. Webhook invalid signature -> 401, valid raw-body HMAC -> 200 disables user immediately
	rawBody := []byte(`{"event":"User.SuspensionStatus.Updated","data":{"id":"` + sub + `","isSuspended":true}}`)
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/logto", bytes.NewReader(rawBody))
	badReq.Header.Set("logto-signature-sha-256", "deadbeef")
	bw := httptest.NewRecorder()
	router.ServeHTTP(bw, badReq)
	if bw.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad webhook sig, got %d", bw.Code)
	}
	mac := hmac.New(sha256.New, []byte(logtoCfg.WebhookSigningKey))
	_, _ = mac.Write(rawBody)
	goodReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/logto", bytes.NewReader(rawBody))
	goodReq.Header.Set("logto-signature-sha-256", hex.EncodeToString(mac.Sum(nil)))
	gw := httptest.NewRecorder()
	router.ServeHTTP(gw, goodReq)
	if gw.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid webhook, got %d: %s", gw.Code, gw.Body.String())
	}
	if dw := doJSONReq(t, router, http.MethodGet, "/api/v1/auth/me", nil, headers); dw.Code != http.StatusUnauthorized {
		t.Fatalf("suspended user must be blocked immediately with 401, got %d", dw.Code)
	}
}
