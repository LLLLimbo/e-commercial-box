package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/store/pg"
)

func mustES384Key(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ES384 key: %v", err)
	}
	return k
}

func makeJWK(kid string, pub *ecdsa.PublicKey) map[string]any {
	pad := func(b []byte) string {
		out := make([]byte, 48)
		copy(out[48-len(b):], b)
		return base64.RawURLEncoding.EncodeToString(out)
	}
	return map[string]any{
		"kty": "EC",
		"crv": "P-384",
		"alg": "ES384",
		"use": "sig",
		"kid": kid,
		"x":   pad(pub.X.Bytes()),
		"y":   pad(pub.Y.Bytes()),
	}
}

func signES384(t *testing.T, key *ecdsa.PrivateKey, kid, iss string, aud any, sub string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES384, jwt.MapClaims{
		"iss": iss,
		"aud": aud,
		"sub": sub,
		"iat": exp.Add(-time.Hour).Unix(),
		"exp": exp.Unix(),
	})
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign ES384: %v", err)
	}
	return signed
}

func TestNormalizeAndFormatLogtoPhone(t *testing.T) {
	for _, raw := range []string{"13800138000", "8613800138000", "+8613800138000", "+86 138-0013-8000"} {
		got, err := NormalizeLogtoPhone(raw)
		if err != nil || got != "13800138000" {
			t.Fatalf("NormalizeLogtoPhone(%q) = %q, %v", raw, got, err)
		}
	}
	for _, bad := range []string{"", "12345", "+15551234567", "+85291234567", "+861555123456", "23800138000"} {
		if _, err := NormalizeLogtoPhone(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	formatted, err := FormatLogtoPhone("13800138000")
	if err != nil || formatted != "8613800138000" {
		t.Fatalf("FormatLogtoPhone = %q, %v", formatted, err)
	}
}

func TestJWKSLogtoVerifierIDTokenAndAccessTokenModes(t *testing.T) {
	k1 := mustES384Key(t)
	var mu sync.Mutex
	keys := []map[string]any{makeJWK("kid-1", &k1.PublicKey)}
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	defer jwksSrv.Close()

	iss := jwksSrv.URL + "/oidc"
	now := time.Now().UTC()

	// Free Plan id_token mode (APIResource empty, aud = DesktopClientID)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idCfg := config.LogtoConfig{
		Enabled:          true,
		Endpoint:         jwksSrv.URL,
		Issuer:           iss,
		JWKSURL:          jwksSrv.URL + "/oidc/jwks",
		DesktopClientID:  "desktop-app",
		AllowedClientIDs: []string{"desktop-app", "web-app"},
	}
	idVerifier, err := NewJWKSLogtoVerifier(ctx, idCfg)
	if err != nil {
		t.Fatalf("NewJWKSLogtoVerifier id_token: %v", err)
	}
	validIDTok := signES384(t, k1, "kid-1", iss, "desktop-app", "logto-u1", now.Add(time.Hour))
	claims, err := idVerifier.Verify(ctx, validIDTok)
	if err != nil || claims.Sub != "logto-u1" {
		t.Fatalf("expected valid id_token, got claims=%+v err=%v", claims, err)
	}

	// Wrong aud, wrong iss, expired, forged HS256, alg=none must fail.
	badTokens := []struct {
		name string
		tok  string
	}{
		{"wrong aud", signES384(t, k1, "kid-1", iss, "other-app", "logto-u1", now.Add(time.Hour))},
		{"wrong iss", signES384(t, k1, "kid-1", "https://evil.example/oidc", "desktop-app", "logto-u1", now.Add(time.Hour))},
		{"expired", signES384(t, k1, "kid-1", iss, "desktop-app", "logto-u1", now.Add(-time.Minute))},
		{"forged HS256", func() string {
			s, _ := SignHS256JWT([]byte("0123456789abcdef0123456789abcdef"), map[string]any{"iss": iss, "aud": "desktop-app", "sub": "u", "exp": now.Add(time.Hour).Unix()})
			return s
		}()},
		{"alg none", base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`)) + "." +
			base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"`+iss+`","aud":"desktop-app","sub":"u","exp":9999999999}`)) + "."},
	}
	for _, tc := range badTokens {
		if _, err := idVerifier.Verify(ctx, tc.tok); err == nil {
			t.Fatalf("expected rejection for %s", tc.name)
		}
	}

	// Pro Plan API Resource access_token mode
	resCfg := idCfg
	resCfg.APIResource = "https://ecommercialbox.xzg.info/api"
	resVerifier, err := NewJWKSLogtoVerifier(ctx, resCfg)
	if err != nil {
		t.Fatalf("NewJWKSLogtoVerifier access_token: %v", err)
	}
	resTok := signES384(t, k1, "kid-1", iss, resCfg.APIResource, "logto-u2", now.Add(time.Hour))
	if got, err := resVerifier.Verify(ctx, resTok); err != nil || got.Sub != "logto-u2" {
		t.Fatalf("expected valid access_token, got %+v err=%v", got, err)
	}
	if _, err := resVerifier.Verify(ctx, validIDTok); err == nil {
		t.Fatalf("access_token mode must reject id_token audience")
	}
}

func TestHTTPLogtoManagementAndTokenCaching(t *testing.T) {
	var tokenCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oidc/token":
			tokenCalls.Add(1)
			u, p, ok := r.BasicAuth()
			if !ok || u != "m2m-id" || p != "m2m-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok-1", "expires_in": 3600})
		case r.Method == http.MethodGet && r.URL.Path == "/api/users/sub-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sub-1", "primaryPhone": "8613800138001", "hasPassword": false, "isSuspended": false})
		case r.Method == http.MethodGet && r.URL.Path == "/api/users":
			q := r.URL.Query()
			if q.Get("search.primaryPhone") != "8613800138001" || q.Get("mode.primaryPhone") != "exact" || q.Get("search.fields") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "sub-1", "primaryPhone": "8613800138001", "hasPassword": true}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/users/sub-1/password/verify":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["password"] == "GoodPass123" {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusUnprocessableEntity)
			}
		case r.Method == http.MethodPatch && (r.URL.Path == "/api/users/sub-1/password" || r.URL.Path == "/api/users/sub-1/is-suspended"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"sub-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/users":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"code":"user.phone_already_in_use"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	mgmt := NewHTTPLogtoManagement(config.LogtoConfig{Endpoint: srv.URL, M2MAppID: "m2m-id", M2MAppSecret: "m2m-secret"}, srv.Client())
	ctx := context.Background()
	u, err := mgmt.GetUser(ctx, "sub-1")
	if err != nil || u.PrimaryPhone != "8613800138001" || u.HasPassword {
		t.Fatalf("unexpected GetUser: %+v err=%v", u, err)
	}
	found, err := mgmt.FindUserByPhone(ctx, "8613800138001")
	if err != nil || found == nil || found.ID != "sub-1" {
		t.Fatalf("unexpected FindUserByPhone: %+v err=%v", found, err)
	}
	if ok, err := mgmt.VerifyPassword(ctx, "sub-1", "GoodPass123"); err != nil || !ok {
		t.Fatalf("expected VerifyPassword true, got %v err=%v", ok, err)
	}
	if ok, err := mgmt.VerifyPassword(ctx, "sub-1", "Wrong"); err != nil || ok {
		t.Fatalf("expected VerifyPassword false, got %v err=%v", ok, err)
	}
	if err := mgmt.UpdatePassword(ctx, "sub-1", "NewPass456"); err != nil {
		t.Fatalf("UpdatePassword failed: %v", err)
	}
	if err := mgmt.SetSuspended(ctx, "sub-1", true); err != nil {
		t.Fatalf("SetSuspended failed: %v", err)
	}
	_, createErr := mgmt.CreateUser(ctx, CreateLogtoUserRequest{PrimaryPhone: "8613800138001"})
	if !IsLogtoConflictError(createErr) {
		t.Fatalf("expected conflict error, got %v", createErr)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected cached M2M token (1 call), got %d", tokenCalls.Load())
	}
}

type fakeLogtoMgmt struct {
	mu       sync.Mutex
	users    map[string]LogtoUser
	password map[string]string
}

func (f *fakeLogtoMgmt) GetUser(_ context.Context, sub string) (LogtoUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[sub]
	if !ok {
		return LogtoUser{}, os.ErrNotExist
	}
	return u, nil
}
func (f *fakeLogtoMgmt) FindUserByPhone(_ context.Context, phone string) (*LogtoUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.PrimaryPhone == phone {
			cp := u
			return &cp, nil
		}
	}
	return nil, nil
}
func (f *fakeLogtoMgmt) VerifyPassword(_ context.Context, sub, pw string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.password[sub] == pw, nil
}
func (f *fakeLogtoMgmt) UpdatePassword(_ context.Context, sub, pw string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[sub]
	u.HasPassword = true
	f.users[sub] = u
	f.password[sub] = pw
	return nil
}
func (f *fakeLogtoMgmt) SetSuspended(_ context.Context, sub string, suspended bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[sub]
	u.IsSuspended = suspended
	f.users[sub] = u
	return nil
}
func (f *fakeLogtoMgmt) CreateUser(_ context.Context, req CreateLogtoUserRequest) (LogtoUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := LogtoUser{ID: "new-" + req.PrimaryPhone, PrimaryPhone: req.PrimaryPhone, HasPassword: req.PasswordDigest != ""}
	f.users[u.ID] = u
	return u, nil
}

type staticLogtoVerifier struct{ sub string }

func (s staticLogtoVerifier) Verify(_ context.Context, _ string) (LogtoClaims, error) {
	return LogtoClaims{Sub: s.sub}, nil
}

func TestSSOProvisionPasswordLifecycleAndWebhooksPG(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pg.NewPool(ctx, dbURL, 5, 1, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.RunMigrations(ctx, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	sub := "logto-sso-test-sub"
	phone := "13900660001"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1 OR logto_sub = $2`, phone, sub)
	defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1 OR logto_sub = $2`, phone, sub) }()

	mgmt := &fakeLogtoMgmt{
		users:    map[string]LogtoUser{sub: {ID: sub, PrimaryPhone: "86" + phone, HasPassword: false}},
		password: map[string]string{},
	}
	cfg := config.LogtoConfig{
		Enabled: true, Endpoint: "https://example.logto.app", Issuer: "https://example.logto.app/oidc",
		JWKSURL: "https://example.logto.app/oidc/jwks", DesktopClientID: "c1", WebhookSigningKey: "whsec-test-1234567890", LegacyAuthEnabled: false,
	}
	svc, err := NewService(db, config.AuthConfig{JWTSecret: "legacy-secret-16chars", AccessTokenTTL: time.Hour, RefreshTokenTTL: 24 * time.Hour}, config.SMSConfig{}, NewAliyunSMSClient(config.SMSConfig{}, true))
	if err != nil {
		t.Fatal(err)
	}
	svc.WithLogto(cfg, staticLogtoVerifier{sub: sub}, mgmt)

	// Concurrent first login provisioning must create exactly one row with hasPassword=false and 0 quota.
	var wg sync.WaitGroup
	ids := make([]string, 4)
	errs := make([]error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			p, e := svc.ResolveOrProvisionUser(ctx, sub, "")
			ids[idx], errs[idx] = p.ID, e
		}(i)
	}
	wg.Wait()
	for i := 0; i < 4; i++ {
		if errs[i] != nil || ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("concurrent provision mismatch: ids=%v errs=%v", ids, errs)
		}
	}
	uid := ids[0]

	// Initial password setup succeeds once, weak password rejected, repeat returns 409 PASSWORD_ALREADY_SET.
	if err := svc.SetInitialPassword(ctx, uid, "short"); err == nil {
		t.Fatal("expected weak password rejection")
	}
	// Concurrent SetInitialPassword must let exactly one caller succeed.
	pwErrs := make([]error, 2)
	var pwWG sync.WaitGroup
	for i := 0; i < 2; i++ {
		pwWG.Add(1)
		go func(idx int) {
			defer pwWG.Done()
			pwErrs[idx] = svc.SetInitialPassword(ctx, uid, "FirstPass123")
		}(i)
	}
	pwWG.Wait()
	wins, already := 0, 0
	for _, e := range pwErrs {
		if e == nil {
			wins++
		} else if domain.IsCode(e, domain.CodePasswordAlreadySet) {
			already++
		} else {
			t.Fatalf("unexpected concurrent SetInitialPassword error: %v", e)
		}
	}
	if wins != 1 || already != 1 {
		t.Fatalf("expected 1 win + 1 already_set, got wins=%d already=%d errs=%v", wins, already, pwErrs)
	}
	var syncedHash string
	if err := db.Pool().QueryRow(ctx, `SELECT COALESCE(password_hash, '') FROM users WHERE id = $1`, uid).Scan(&syncedHash); err != nil {
		t.Fatalf("query synced hash after SetInitialPassword: %v", err)
	}
	if ok, err := VerifyPassword("FirstPass123", syncedHash); err != nil || !ok {
		t.Fatalf("expected local password_hash synced after SetInitialPassword: ok=%v err=%v", ok, err)
	}
	if err := svc.SetInitialPassword(ctx, uid, "SecondPass456"); !domain.IsCode(err, domain.CodePasswordAlreadySet) {
		t.Fatalf("expected PASSWORD_ALREADY_SET, got %v", err)
	}

	// Wrong old password locks out on 5th try.
	for i := 0; i < 4; i++ {
		if err := svc.ChangePassword(ctx, uid, ChangePasswordRequest{OldPassword: "wrong", NewPassword: "NewPass789"}); !domain.IsCode(err, domain.CodeUnauthorized) {
			t.Fatalf("try %d expected UNAUTHORIZED, got %v", i+1, err)
		}
	}
	if err := svc.ChangePassword(ctx, uid, ChangePasswordRequest{OldPassword: "wrong", NewPassword: "NewPass789"}); !domain.IsCode(err, domain.CodeAccountLocked) {
		t.Fatalf("5th try expected ACCOUNT_LOCKED, got %v", err)
	}
	// Advance clock past lockout and change password cleanly.
	svc.SetClock(func() time.Time { return time.Now().UTC().Add(16 * time.Minute) })
	if err := svc.ChangePassword(ctx, uid, ChangePasswordRequest{OldPassword: "FirstPass123", NewPassword: "ChangedPass99"}); err != nil {
		t.Fatalf("ChangePassword after lockout failed: %v", err)
	}
	if err := db.Pool().QueryRow(ctx, `SELECT COALESCE(password_hash, '') FROM users WHERE id = $1`, uid).Scan(&syncedHash); err != nil {
		t.Fatalf("query synced hash after ChangePassword: %v", err)
	}
	if ok, err := VerifyPassword("ChangedPass99", syncedHash); err != nil || !ok {
		t.Fatalf("expected local password_hash updated to new password: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyPassword("FirstPass123", syncedHash); err != nil || ok {
		t.Fatalf("expected old local password_hash invalidated: ok=%v err=%v", ok, err)
	}

	// Webhook HMAC validation + suspension & data update & deletion.
	sign := func(body []byte) string {
		m := hmac.New(sha256.New, []byte(cfg.WebhookSigningKey))
		_, _ = m.Write(body)
		return hex.EncodeToString(m.Sum(nil))
	}
	suspendBody := []byte(`{"event":"User.SuspensionStatus.Updated","data":{"id":"` + sub + `","isSuspended":true}}`)
	if err := svc.HandleLogtoWebhook(ctx, suspendBody, "bad-sig"); !domain.IsCode(err, domain.CodeUnauthorized) {
		t.Fatalf("expected invalid sig rejection, got %v", err)
	}
	if err := svc.HandleLogtoWebhook(ctx, suspendBody, sign(suspendBody)); err != nil {
		t.Fatalf("suspend webhook failed: %v", err)
	}
	me, err := svc.GetMe(ctx, uid)
	if err != nil || me.Status != "disabled" || !me.HasPassword || me.AuthProvider != "logto" {
		t.Fatalf("unexpected profile after suspend: %+v err=%v", me, err)
	}
	unsuspendBody := []byte(`{"event":"User.SuspensionStatus.Updated","data":{"id":"` + sub + `","isSuspended":false}}`)
	_ = svc.HandleLogtoWebhook(ctx, unsuspendBody, sign(unsuspendBody))
	updateBody := []byte(`{"event":"User.Data.Updated","data":{"id":"` + sub + `","primaryPhone":"8613900660002","hasPassword":false}}`)
	if err := svc.HandleLogtoWebhook(ctx, updateBody, sign(updateBody)); err != nil {
		t.Fatalf("data update webhook failed: %v", err)
	}
	me, _ = svc.GetMe(ctx, uid)
	if me.Phone != "13900660002" || me.HasPassword {
		t.Fatalf("unexpected profile after data update: %+v", me)
	}
	// Test real Logto User.Deleted payload ("data": null + params/path context) preserves row and clears logto_sub.
	delBody := []byte(`{"event":"User.Deleted","data":null,"params":{"userId":"` + sub + `"},"path":"/api/users/` + sub + `"}`)
	if err := svc.HandleLogtoWebhook(ctx, delBody, sign(delBody)); err != nil {
		t.Fatalf("delete webhook failed: %v", err)
	}
	if me, err = svc.GetMe(ctx, uid); err != nil || me.Status != "disabled" || me.AuthProvider != "legacy" {
		t.Fatalf("unexpected profile after delete webhook: %+v err=%v", me, err)
	}
	// Test JIT bind propagates remote suspension to legacy active user, and phone conflict on webhook returns nil.
	legacyPhone := "13900660003"
	legacySub := "logto-legacy-suspended"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1 OR logto_sub = $2`, legacyPhone, legacySub)
	var legacyID string
	if err := db.Pool().QueryRow(ctx, `INSERT INTO users (phone, password_hash, has_password, status) VALUES ($1, '$argon2id$test', true, 'active') RETURNING id::text`, legacyPhone).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, legacyID) }()
	mgmt.mu.Lock()
	mgmt.users[legacySub] = LogtoUser{ID: legacySub, PrimaryPhone: "86" + legacyPhone, HasPassword: true, IsSuspended: true}
	mgmt.mu.Unlock()
	bound, err := svc.ResolveOrProvisionUser(ctx, legacySub, "")
	if err != nil || bound.ID != legacyID || bound.Status != "disabled" {
		t.Fatalf("expected legacy bind to propagate suspension, got %+v err=%v", bound, err)
	}
	conflictBody := []byte(`{"event":"User.Data.Updated","data":{"id":"` + legacySub + `","primaryPhone":"8613900660002"}}`)
	if err := svc.HandleLogtoWebhook(ctx, conflictBody, sign(conflictBody)); err != nil {
		t.Fatalf("phone conflict webhook must not return 500, got %v", err)
	}
	// Re-check User.Deleted with context.path only.
	delPathBody := []byte(`{"event":"User.Deleted","data":null,"context":{"path":"/api/users/` + legacySub + `?foo=1"}}`)
	if err := svc.HandleLogtoWebhook(ctx, delPathBody, sign(delPathBody)); err != nil {
		t.Fatalf("delete webhook via context.path failed: %v", err)
	}
	if me, err = svc.GetMe(ctx, legacyID); err != nil || me.AuthProvider != "legacy" || me.Status != "disabled" {
		t.Fatalf("expected context.path User.Deleted to clear logto_sub, got %+v err=%v", me, err)
	}
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, uid)
}

func TestVerifyWebhookSignatureEmptyRejected(t *testing.T) {
	if VerifyWebhookSignature("", []byte("{}"), strings.Repeat("a", 64)) {
		t.Fatal("empty key must fail")
	}
	if VerifyWebhookSignature("key", []byte("{}"), "") {
		t.Fatal("empty sig must fail")
	}
}
