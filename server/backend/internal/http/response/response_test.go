package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
)

func TestResponseEnvelopeOKAndError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(RequestIDKey, "req_test123")
		c.Next()
	})
	r.GET("/ok", func(c *gin.Context) {
		OK(c, map[string]int{"count": 3})
	})
	r.GET("/domain-err", func(c *gin.Context) {
		AbortError(c, domain.ErrProjectReadonlyExpired())
	})
	r.GET("/raw-err", func(c *gin.Context) {
		AbortError(c, errors.New("secret sql password leak"))
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var env Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Code != "OK" || env.RequestID != "req_test123" {
		t.Fatalf("unexpected envelope: %+v", env)
	}

	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/domain-err", nil))
	if w2.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w2.Code)
	}
	var env2 Envelope
	_ = json.Unmarshal(w2.Body.Bytes(), &env2)
	if env2.Code != domain.CodeProjectReadonlyExpired {
		t.Fatalf("expected %s, got %s", domain.CodeProjectReadonlyExpired, env2.Code)
	}

	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/raw-err", nil))
	if w3.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w3.Code)
	}
	if bytes := w3.Body.String(); bytes == "" || string(bytes[0]) != "{" {
		t.Fatalf("unexpected body: %s", bytes)
	}
}
