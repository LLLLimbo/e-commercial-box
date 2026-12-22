package domain

import (
	"errors"
	"net/http"
)

const (
	CodeOK                     = "OK"
	CodeInvalidArgument        = "INVALID_ARGUMENT"
	CodeMissingIdempotencyKey  = "MISSING_IDEMPOTENCY_KEY"
	CodeUnauthorized           = "UNAUTHORIZED"
	CodeForbidden              = "FORBIDDEN"
	CodeNotFound               = "NOT_FOUND"
	CodeConflict               = "CONFLICT"
	CodeIdempotencyConflict    = "IDEMPOTENCY_CONFLICT"
	CodeInternalError          = "INTERNAL_ERROR"
	CodeServiceUnavailable     = "SERVICE_UNAVAILABLE"
	CodeClientUpgradeRequired  = "CLIENT_UPGRADE_REQUIRED"
	CodeSMSRateLimited         = "SMS_RATE_LIMITED"
	CodeRateLimited            = "RATE_LIMITED"
	CodeAccountLocked          = "ACCOUNT_LOCKED"
	CodeZeroQuotaBlocked       = "ZERO_QUOTA_BLOCKED"
	CodeQuotaInsufficient      = "QUOTA_INSUFFICIENT"
	CodeReanalyzeLimitExceeded = "REANALYZE_LIMIT_EXCEEDED"
	CodeProjectReadonlyExpired = "PROJECT_READONLY_EXPIRED"
	CodeAssetExpiredFromCloud  = "ASSET_EXPIRED_FROM_CLOUD"
	CodeRedeemInvalidOrUsed    = "REDEEM_INVALID_OR_USED"
	CodeFileTooLarge           = "FILE_TOO_LARGE"
	CodeUnsupportedMediaType   = "UNSUPPORTED_MEDIA_TYPE"
	CodePasswordAlreadySet     = "PASSWORD_ALREADY_SET"
	CodeLegacyAuthDisabled     = "LEGACY_AUTH_DISABLED"
)

// AppError represents a domain or API error with an explicit error code and HTTP status.
type AppError struct {
	Code       string `json:"code"`
	HTTPStatus int    `json:"-"`
	Message    string `json:"message"`
	Details    any    `json:"details,omitempty"`
	Err        error  `json:"-"`
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Code + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewError builds a domain AppError without an underlying cause.
func NewError(code string, status int, message string) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: status,
		Message:    message,
	}
}

// WrapError wraps an underlying error into an AppError.
func WrapError(code string, status int, message string, err error) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: status,
		Message:    message,
		Err:        err,
	}
}

// AsAppError extracts an AppError from an error chain.
func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

// IsCode checks whether err or any wrapped error matches the given domain error code.
func IsCode(err error, code string) bool {
	appErr, ok := AsAppError(err)
	return ok && appErr.Code == code
}

func ErrClientUpgradeRequired(minVersion string) *AppError {
	return &AppError{
		Code:       CodeClientUpgradeRequired,
		HTTPStatus: http.StatusUpgradeRequired,
		Message:    "client version is below minimum required version",
		Details:    map[string]string{"minRequiredVersion": minVersion},
	}
}

func ErrSMSRateLimited(msg string) *AppError {
	return NewError(CodeSMSRateLimited, http.StatusTooManyRequests, msg)
}

func ErrAccountLocked(msg string) *AppError {
	return NewError(CodeAccountLocked, http.StatusLocked, msg)
}

func ErrZeroQuotaBlocked() *AppError {
	return NewError(CodeZeroQuotaBlocked, http.StatusPaymentRequired, "available quota is zero")
}

func ErrQuotaInsufficient(required, available int64) *AppError {
	return &AppError{
		Code:       CodeQuotaInsufficient,
		HTTPStatus: http.StatusPaymentRequired,
		Message:    "available quota is insufficient",
		Details:    map[string]int64{"required": required, "available": available},
	}
}

func ErrReanalyzeLimitExceeded() *AppError {
	return NewError(CodeReanalyzeLimitExceeded, http.StatusForbidden, "reanalyze limit exceeded")
}

func ErrProjectReadonlyExpired() *AppError {
	return NewError(CodeProjectReadonlyExpired, http.StatusForbidden, "project has expired after 7 days and is read-only")
}

func ErrAssetExpiredFromCloud() *AppError {
	return NewError(CodeAssetExpiredFromCloud, http.StatusGone, "asset has expired from cloud storage")
}

func ErrRedeemInvalidOrUsed() *AppError {
	return NewError(CodeRedeemInvalidOrUsed, http.StatusBadRequest, "redemption code is invalid, already redeemed, or voided")
}
