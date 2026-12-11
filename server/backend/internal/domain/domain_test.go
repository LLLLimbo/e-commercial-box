package domain

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestAppErrorCodesAndStatuses(t *testing.T) {
	cases := []struct {
		name   string
		err    *AppError
		code   string
		status int
	}{
		{"upgrade", ErrClientUpgradeRequired("1.2.0"), CodeClientUpgradeRequired, http.StatusUpgradeRequired},
		{"sms rate", ErrSMSRateLimited("too fast"), CodeSMSRateLimited, http.StatusTooManyRequests},
		{"locked", ErrAccountLocked("locked"), CodeAccountLocked, http.StatusLocked},
		{"zero quota", ErrZeroQuotaBlocked(), CodeZeroQuotaBlocked, http.StatusPaymentRequired},
		{"insufficient", ErrQuotaInsufficient(5, 2), CodeQuotaInsufficient, http.StatusPaymentRequired},
		{"reanalyze", ErrReanalyzeLimitExceeded(), CodeReanalyzeLimitExceeded, http.StatusForbidden},
		{"readonly", ErrProjectReadonlyExpired(), CodeProjectReadonlyExpired, http.StatusForbidden},
		{"asset expired", ErrAssetExpiredFromCloud(), CodeAssetExpiredFromCloud, http.StatusGone},
		{"redeem invalid", ErrRedeemInvalidOrUsed(), CodeRedeemInvalidOrUsed, http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Code != tc.code {
				t.Fatalf("expected code %s, got %s", tc.code, tc.err.Code)
			}
			if tc.err.HTTPStatus != tc.status {
				t.Fatalf("expected status %d, got %d", tc.status, tc.err.HTTPStatus)
			}
			if !IsCode(tc.err, tc.code) {
				t.Fatalf("IsCode returned false for %s", tc.code)
			}
		})
	}
}

func TestWrapAndAsAppError(t *testing.T) {
	root := errors.New("db timeout")
	wrapped := WrapError(CodeInternalError, http.StatusInternalServerError, "query failed", root)
	if !errors.Is(wrapped, root) {
		t.Fatalf("expected wrapped error to unwrap root cause")
	}
	got, ok := AsAppError(wrapped)
	if !ok || got.Code != CodeInternalError {
		t.Fatalf("AsAppError failed: %+v, ok=%v", got, ok)
	}
}

func TestCompareSemVer(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.2.0", "1.10.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.2.3-beta.1", "1.2.3", 0},
	}
	for _, tc := range tests {
		got, err := CompareSemVer(tc.a, tc.b)
		if err != nil {
			t.Fatalf("unexpected error for (%s,%s): %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Fatalf("CompareSemVer(%s,%s)=%d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if _, err := CompareSemVer("bad", "1.0.0"); err == nil {
		t.Fatalf("expected error for invalid semver")
	}
}

func TestNormalizeReleasePlatform(t *testing.T) {
	cases := []struct {
		in    string
		want  ReleasePlatform
		valid bool
	}{
		{"windows-x86_64", ReleasePlatformWindowsX64, true},
		{"macos-aarch64", ReleasePlatformMacOSArm64, true},
		{"macos-x86_64", ReleasePlatformMacOSX64, true},
		{"darwin-aarch64", ReleasePlatformMacOSArm64, true},
		{"DARWIN-X86_64", ReleasePlatformMacOSX64, true},
		{" linux-x86_64 ", ReleasePlatform("linux-x86_64"), false},
	}
	for _, tc := range cases {
		got := NormalizeReleasePlatform(tc.in)
		if got != tc.want {
			t.Fatalf("NormalizeReleasePlatform(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if IsValidReleasePlatform(string(got)) != tc.valid {
			t.Fatalf("IsValidReleasePlatform(%q) = %v, want %v", got, IsValidReleasePlatform(string(got)), tc.valid)
		}
	}
}

func TestProjectAndAssetHelpers(t *testing.T) {
	now := time.Now().UTC()
	p := Project{ExpiresAt: now.Add(-time.Second)}
	if !p.IsExpired(now) {
		t.Fatalf("expected project to be expired")
	}
	asset := ProjectAsset{Width: 1152, Height: 1536, ExpiresAt: now.Add(time.Hour)}
	if asset.IsExpired(now) {
		t.Fatalf("expected asset not to be expired")
	}
	if !asset.HasValid3x4Ratio() {
		t.Fatalf("expected 1152x1536 to match 3:4 ratio")
	}
	badAsset := ProjectAsset{Width: 1000, Height: 1000}
	if badAsset.HasValid3x4Ratio() {
		t.Fatalf("expected 1000x1000 not to match 3:4 ratio")
	}
}
