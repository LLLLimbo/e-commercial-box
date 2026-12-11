package secretbox

import (
	"strings"
	"testing"
)

func TestEncryptDecryptRoundTripAndLegacyCompat(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	plain := "sk-live-secret-abcdef1234"

	enc, err := Encrypt(key, plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if !strings.HasPrefix(enc, encryptedPrefix) {
		t.Fatalf("expected prefix %q, got %q", encryptedPrefix, enc)
	}
	dec, err := Decrypt(key, enc)
	if err != nil || dec != plain {
		t.Fatalf("Decrypt failed: got %q err=%v", dec, err)
	}
	legacyDec, err := Decrypt(key, strings.TrimPrefix(enc, encryptedPrefix))
	if err != nil || legacyDec != plain {
		t.Fatalf("legacy Decrypt failed: got %q err=%v", legacyDec, err)
	}
	if _, err := Decrypt([]byte("wrong-key-32-bytes-0000000000000"), enc); err == nil {
		t.Fatal("expected wrong key to fail decryption")
	}
	if _, err := Encrypt([]byte("short"), plain); err == nil {
		t.Fatal("expected short key to fail")
	}
}

func TestMask(t *testing.T) {
	if got := Mask("  "); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
	if got := Mask("12345678"); got != "****" {
		t.Fatalf("expected ****, got %q", got)
	}
	if got := Mask("sk-very-secret-key-9999"); got != "sk-****9999" {
		t.Fatalf("expected sk-****9999, got %q", got)
	}
}
