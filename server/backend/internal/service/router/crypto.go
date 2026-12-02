package router

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

const encryptedPrefix = "enc:v1:"

// EncryptAPIKey encrypts an upstream API key using AES-256-GCM.
func EncryptAPIKey(key []byte, plaintext string) (string, error) {
	if len(key) != 32 {
		return "", fmt.Errorf("AES-256-GCM key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encryptedPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptAPIKey decrypts an AES-256-GCM encrypted upstream API key.
func DecryptAPIKey(key []byte, encoded string) (string, error) {
	if len(key) != 32 {
		return "", fmt.Errorf("AES-256-GCM key must be 32 bytes, got %d", len(key))
	}
	raw := strings.TrimSpace(encoded)
	if raw == "" {
		return "", fmt.Errorf("empty encrypted api key")
	}
	raw = strings.TrimPrefix(raw, encryptedPrefix)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", fmt.Errorf("decode encrypted api key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(data) < ns {
		return "", fmt.Errorf("ciphertext too short")
	}
	plain, err := gcm.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt api key: %w", err)
	}
	return string(plain), nil
}
