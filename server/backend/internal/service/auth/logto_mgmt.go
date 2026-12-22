package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/config"
)

// LogtoUser represents the subset of user profile fields fetched from Logto Management API.
type LogtoUser struct {
	ID           string `json:"id"`
	PrimaryPhone string `json:"primaryPhone"`
	HasPassword  bool   `json:"hasPassword"`
	IsSuspended  bool   `json:"isSuspended"`
}

// CreateLogtoUserRequest creates or imports a user (optionally carrying a pre-hashed Argon2id digest).
type CreateLogtoUserRequest struct {
	PrimaryPhone      string         `json:"primaryPhone"`
	PasswordDigest    string         `json:"passwordDigest,omitempty"`
	PasswordAlgorithm string         `json:"passwordAlgorithm,omitempty"`
	CustomData        map[string]any `json:"customData,omitempty"`
}

// LogtoManagement abstracts Logto Management API operations for SSO and user migration.
type LogtoManagement interface {
	GetUser(ctx context.Context, sub string) (LogtoUser, error)
	FindUserByPhone(ctx context.Context, phoneDigits string) (*LogtoUser, error)
	VerifyPassword(ctx context.Context, sub, password string) (bool, error)
	UpdatePassword(ctx context.Context, sub, newPassword string) error
	SetSuspended(ctx context.Context, sub string, suspended bool) error
	CreateUser(ctx context.Context, req CreateLogtoUserRequest) (LogtoUser, error)
}

// HTTPLogtoManagement calls Logto Cloud's Management API using cached M2M client credentials.
type HTTPLogtoManagement struct {
	endpoint     string
	appID        string
	appSecret    string
	httpClient   *http.Client
	nowFn        func() time.Time
	mu           sync.Mutex
	cachedToken  string
	tokenExpires time.Time
}

// NewHTTPLogtoManagement constructs an HTTP Management API client from LogtoConfig.
func NewHTTPLogtoManagement(cfg config.LogtoConfig, httpClient *http.Client) *HTTPLogtoManagement {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &HTTPLogtoManagement{
		endpoint:   strings.TrimRight(cfg.Endpoint, "/"),
		appID:      cfg.M2MAppID,
		appSecret:  cfg.M2MAppSecret,
		httpClient: httpClient,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

func (c *HTTPLogtoManagement) GetUser(ctx context.Context, sub string) (LogtoUser, error) {
	status, raw, err := c.doJSON(ctx, http.MethodGet, "/api/users/"+url.PathEscape(sub), nil)
	if err != nil {
		return LogtoUser{}, err
	}
	if status >= 300 {
		return LogtoUser{}, fmt.Errorf("logto get user status=%d", status)
	}
	var user LogtoUser
	if err := json.Unmarshal(raw, &user); err != nil {
		return LogtoUser{}, err
	}
	return user, nil
}

func (c *HTTPLogtoManagement) FindUserByPhone(ctx context.Context, phoneDigits string) (*LogtoUser, error) {
	q := url.Values{
		"search.primaryPhone": {phoneDigits},
		"mode.primaryPhone":   {"exact"},
	}
	status, raw, err := c.doJSON(ctx, http.MethodGet, "/api/users?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("logto find user status=%d", status)
	}
	var list []LogtoUser
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].PrimaryPhone == phoneDigits {
			return &list[i], nil
		}
	}
	return nil, nil
}

func (c *HTTPLogtoManagement) VerifyPassword(ctx context.Context, sub, password string) (bool, error) {
	status, _, err := c.doJSON(ctx, http.MethodPost, "/api/users/"+url.PathEscape(sub)+"/password/verify", map[string]string{
		"password": password,
	})
	if err != nil {
		return false, err
	}
	if status == http.StatusNoContent {
		return true, nil
	}
	if status == http.StatusUnprocessableEntity {
		return false, nil
	}
	return false, fmt.Errorf("logto verify password status=%d", status)
}

func (c *HTTPLogtoManagement) UpdatePassword(ctx context.Context, sub, newPassword string) error {
	status, _, err := c.doJSON(ctx, http.MethodPatch, "/api/users/"+url.PathEscape(sub)+"/password", map[string]string{
		"password": newPassword,
	})
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("logto update password status=%d", status)
	}
	return nil
}

func (c *HTTPLogtoManagement) SetSuspended(ctx context.Context, sub string, suspended bool) error {
	status, _, err := c.doJSON(ctx, http.MethodPatch, "/api/users/"+url.PathEscape(sub)+"/is-suspended", map[string]bool{
		"isSuspended": suspended,
	})
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("logto set suspended status=%d", status)
	}
	return nil
}

func (c *HTTPLogtoManagement) CreateUser(ctx context.Context, req CreateLogtoUserRequest) (LogtoUser, error) {
	status, raw, err := c.doJSON(ctx, http.MethodPost, "/api/users", req)
	if err != nil {
		return LogtoUser{}, err
	}
	if status == http.StatusUnprocessableEntity || status == http.StatusConflict {
		return LogtoUser{}, &logtoStatusError{Status: status, Body: string(raw)}
	}
	if status >= 300 {
		return LogtoUser{}, fmt.Errorf("logto create user status=%d", status)
	}
	var user LogtoUser
	if err := json.Unmarshal(raw, &user); err != nil {
		return LogtoUser{}, err
	}
	return user, nil
}

type logtoStatusError struct {
	Status int
	Body   string
}

func (e *logtoStatusError) Error() string {
	return fmt.Sprintf("logto api status=%d", e.Status)
}

// IsLogtoConflictError reports whether CreateUser failed due to duplicate identifier.
func IsLogtoConflictError(err error) bool {
	var se *logtoStatusError
	return errors.As(err, &se) && (se.Status == http.StatusConflict || strings.Contains(se.Body, "already_in_use") || strings.Contains(se.Body, "phone_already_in_use"))
}
