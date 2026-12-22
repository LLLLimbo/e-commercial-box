package clientapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type mockAuthCode struct {
	nonce       string
	challenge   string
	redirectURI string
	clientID    string
}

type mockLogtoServer struct {
	server *httptest.Server
	key    *ecdsa.PrivateKey
	kid    string
	sub    string
	phone  string

	mu          sync.Mutex
	seq         int
	hasPassword bool
	password    string
	codes       map[string]mockAuthCode
	refresh     map[string]bool
}

func startMockLogtoServer(t *testing.T, sub, mainlandPhone string) *mockLogtoServer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := &mockLogtoServer{
		key:     key,
		kid:     "mock-es384-1",
		sub:     sub,
		phone:   "86" + mainlandPhone,
		codes:   map[string]mockAuthCode{},
		refresh: map[string]bool{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/jwks", m.handleJWKS)
	mux.HandleFunc("/oidc/auth", m.handleAuth)
	mux.HandleFunc("/oidc/token", m.handleToken)
	mux.HandleFunc("/oidc/token/revocation", m.handleRevoke)
	mux.HandleFunc("/api/users/", m.handleUserAPI)
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockLogtoServer) handleJWKS(w http.ResponseWriter, _ *http.Request) {
	pad := func(b []byte) string {
		out := make([]byte, 48)
		copy(out[48-len(b):], b)
		return base64.RawURLEncoding.EncodeToString(out)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"keys": []map[string]any{{
			"kty": "EC", "crv": "P-384", "alg": "ES384", "use": "sig", "kid": m.kid,
			"x": pad(m.key.PublicKey.X.Bytes()), "y": pad(m.key.PublicKey.Y.Bytes()),
		}},
	})
}

func (m *mockLogtoServer) handleAuth(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("prompt") != "consent" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.seq++
	code := fmt.Sprintf("mock-code-%d", m.seq)
	m.codes[code] = mockAuthCode{
		nonce:       q.Get("nonce"),
		challenge:   q.Get("code_challenge"),
		redirectURI: q.Get("redirect_uri"),
		clientID:    q.Get("client_id"),
	}
	m.mu.Unlock()
	target, _ := url.Parse(q.Get("redirect_uri"))
	rq := target.Query()
	rq.Set("code", code)
	rq.Set("state", q.Get("state"))
	target.RawQuery = rq.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (m *mockLogtoServer) handleToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if r.Form.Get("grant_type") == "client_credentials" {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "m2m-tok", "expires_in": 3600})
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var nonce string
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		code := r.Form.Get("code")
		entry, ok := m.codes[code]
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delete(m.codes, code)
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != entry.challenge ||
			r.Form.Get("redirect_uri") != entry.redirectURI ||
			r.Form.Get("client_id") != entry.clientID {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		nonce = entry.nonce
	case "refresh_token":
		rt := r.Form.Get("refresh_token")
		if !m.refresh[rt] {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delete(m.refresh, rt)
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	m.seq++
	nextRT := fmt.Sprintf("mock-rt-%d", m.seq)
	m.refresh[nextRT] = true
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"iss": m.server.URL + "/oidc",
		"aud": "native-test",
		"sub": m.sub,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES384, claims)
	tok.Header["kid"] = m.kid
	idTok, _ := tok.SignedString(m.key)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id_token":      idTok,
		"access_token":  "opaque-mock",
		"refresh_token": nextRT,
	})
}

func (m *mockLogtoServer) handleRevoke(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	m.mu.Lock()
	delete(m.refresh, r.Form.Get("token"))
	m.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (m *mockLogtoServer) handleUserAPI(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/users/")
	parts := strings.Split(rest, "/")
	if parts[0] != m.sub {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": m.sub, "primaryPhone": m.phone, "hasPassword": m.hasPassword, "isSuspended": false,
		})
	case len(parts) == 3 && parts[1] == "password" && parts[2] == "verify" && r.Method == http.MethodPost:
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["password"] == m.password {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
	case len(parts) == 2 && parts[1] == "password" && r.Method == http.MethodPatch:
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.password = body["password"]
		m.hasPassword = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"` + m.sub + `"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
