package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"

	"e-commercial-box/server/backend/internal/domain"
)

const (
	argonMemoryKiB uint32 = 64 * 1024
	argonTime      uint32 = 3
	argonThreads   uint8  = 2
	argonKeyLen    uint32 = 32
	argonSaltLen          = 16
)

var mainlandPhoneRe = regexp.MustCompile(`^1[3-9]\d{9}$`)

// ValidateMainlandPhone checks for a valid 11-digit mainland China mobile number.
func ValidateMainlandPhone(phone string) error {
	if !mainlandPhoneRe.MatchString(strings.TrimSpace(phone)) {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "phone must be a valid 11-digit mainland China mobile number")
	}
	return nil
}

// ValidatePasswordStrength enforces 8-32 chars containing at least one letter and one digit.
func ValidatePasswordStrength(password string) error {
	n := len(password)
	if n < 8 || n > 32 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "password must be 8-32 characters")
	}
	var hasLetter, hasDigit bool
	for i := 0; i < len(password); i++ {
		b := password[i]
		if b <= 0x20 || b >= 0x7f {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "password contains invalid characters")
		}
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') {
			hasLetter = true
		} else if b >= '0' && b <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "password must contain both letters and digits")
	}
	return nil
}

// HashPassword hashes password with Argon2id using a random 16-byte salt.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password cannot be empty")
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate argon2id salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemoryKiB,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword compares a plaintext password against a PHC-formatted Argon2id hash.
func VerifyPassword(password, encoded string) (bool, error) {
	mem, t, p, salt, expected, err := parseArgon2Hash(encoded)
	if err != nil {
		return false, err
	}
	actual := argon2.IDKey([]byte(password), salt, t, mem, p, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func parseArgon2Hash(encoded string) (mem, t uint32, p uint8, salt, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2id hash format")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return 0, 0, 0, nil, nil, errors.New("unsupported argon2id version")
	}
	var threads uint64
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			return 0, 0, 0, nil, nil, errors.New("invalid argon2id params")
		}
		val, parseErr := strconv.ParseUint(pair[1], 10, 32)
		if parseErr != nil {
			return 0, 0, 0, nil, nil, parseErr
		}
		switch pair[0] {
		case "m":
			mem = uint32(val)
		case "t":
			t = uint32(val)
		case "p":
			threads = val
		}
	}
	if mem == 0 || t == 0 || threads == 0 || threads > 255 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2id cost parameters")
	}
	p = uint8(threads)

	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return 0, 0, 0, nil, nil, fmt.Errorf("decode salt: %w", err)
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return 0, 0, 0, nil, nil, fmt.Errorf("decode hash: %w", err)
	}
	return mem, t, p, salt, hash, nil
}
