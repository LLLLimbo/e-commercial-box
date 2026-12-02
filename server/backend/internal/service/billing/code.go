package billing

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// Excludes visually ambiguous characters: 0, O, 1, I, L.
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

var validCodeChar = buildValidCharSet()

func buildValidCharSet() [256]bool {
	var set [256]bool
	for i := 0; i < len(codeAlphabet); i++ {
		set[codeAlphabet[i]] = true
	}
	return set
}

// GenerateRedeemCode produces a high-entropy 16-char code and its XXXX-XXXX-XXXX-XXXX display form.
func GenerateRedeemCode() (formatted string, normalized string, err error) {
	buf := make([]byte, 16)
	maxIdx := big.NewInt(int64(len(codeAlphabet)))
	for i := range buf {
		n, randErr := rand.Int(rand.Reader, maxIdx)
		if randErr != nil {
			return "", "", fmt.Errorf("generate redeem code char: %w", randErr)
		}
		buf[i] = codeAlphabet[n.Int64()]
	}
	normalized = string(buf)
	return FormatCode(normalized), normalized, nil
}

// NormalizeCode strips spaces/hyphens, uppercases, and validates 16 allowed alphabet characters.
func NormalizeCode(raw string) (string, error) {
	var b strings.Builder
	b.Grow(16)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '-' || c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		if c >= 'a' && c <= 'z' {
			c = c - 'a' + 'A'
		}
		if !validCodeChar[c] {
			return "", domain.ErrRedeemInvalidOrUsed()
		}
		b.WriteByte(c)
	}
	if b.Len() != 16 {
		return "", domain.ErrRedeemInvalidOrUsed()
	}
	return b.String(), nil
}

// FormatCode formats a 16-char normalized code as XXXX-XXXX-XXXX-XXXX.
func FormatCode(normalized string) string {
	if len(normalized) != 16 {
		return normalized
	}
	return normalized[0:4] + "-" + normalized[4:8] + "-" + normalized[8:12] + "-" + normalized[12:16]
}

// MaskCode masks the middle 8 characters of a 16-char normalized code: AB34-****-****-XY89.
func MaskCode(normalized string) string {
	if len(normalized) != 16 {
		return "****-****-****-****"
	}
	return normalized[0:4] + "-****-****-" + normalized[12:16]
}

// HashCode computes HMAC-SHA256 hex digest of a normalized redemption code.
func HashCode(secret []byte, normalized string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(normalized))
	return hex.EncodeToString(mac.Sum(nil))
}

// BuildBatchCSV builds a CSV export buffer containing plaintext codes for external card delivery.
func BuildBatchCSV(batchName, pkgName string, quotaAmount int64, formattedCodes []string) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"batch_name", "package_name", "quota_amount", "code"}); err != nil {
		return nil, err
	}
	qStr := strconv.FormatInt(quotaAmount, 10)
	for _, code := range formattedCodes {
		if err := w.Write([]string{batchName, pkgName, qStr, code}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type csvEntry struct {
	data      []byte
	expiresAt time.Time
}

type oneTimeCSVStore struct {
	mu      sync.Mutex
	entries map[string]csvEntry
}

func newOneTimeCSVStore() *oneTimeCSVStore {
	return &oneTimeCSVStore{entries: make(map[string]csvEntry)}
}

func (s *oneTimeCSVStore) Put(batchID string, data []byte, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.entries {
		if !now.Before(v.expiresAt) {
			delete(s.entries, k)
		}
	}
	cp := append([]byte(nil), data...)
	s.entries[batchID] = csvEntry{
		data:      cp,
		expiresAt: now.Add(30 * time.Minute),
	}
}

func (s *oneTimeCSVStore) Take(batchID string, now time.Time) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[batchID]
	if !ok {
		return nil, domain.NewError(domain.CodeNotFound, http.StatusGone, "batch CSV export has already been consumed or expired")
	}
	delete(s.entries, batchID)
	if !now.Before(entry.expiresAt) {
		return nil, errors.New("batch CSV export expired")
	}
	return entry.data, nil
}
