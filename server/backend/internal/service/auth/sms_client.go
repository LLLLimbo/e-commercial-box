package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/config"
)

const (
	defaultAliyunSMSEndpoint = "https://dysmsapi.aliyuncs.com"
	aliyunSMSAction          = "SendSms"
	aliyunSMSVersion         = "2017-05-25"
	emptyBodySHA256          = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// SMSSender dispatches verification codes via SMS.
type SMSSender interface {
	SendCode(ctx context.Context, phone, templateCode, code string) error
}

// SentSMSRecord captures mock SMS dispatches for test inspection.
type SentSMSRecord struct {
	Phone        string
	TemplateCode string
	Code         string
	SentAt       time.Time
}

// SMSReceipt records non-sensitive gateway confirmation metadata from Aliyun SMS.
type SMSReceipt struct {
	Code      string
	Message   string
	RequestID string
	BizID     string
}

// AliyunSMSClient sends SMS using Aliyun OpenAPI v3 (ACS3-HMAC-SHA256) or Mock mode.
type AliyunSMSClient struct {
	cfg        config.SMSConfig
	endpoint   string
	mockMode   bool
	httpClient *http.Client

	mu          sync.Mutex
	mockSent    []SentSMSRecord
	lastReceipt SMSReceipt
}

// NewAliyunSMSClient constructs an AliyunSMSClient honoring config and SMS_MOCK_MODE.
func NewAliyunSMSClient(cfg config.SMSConfig, mockMode bool) *AliyunSMSClient {
	envMock := strings.EqualFold(strings.TrimSpace(os.Getenv("SMS_MOCK_MODE")), "true")
	effectiveMock := mockMode || envMock || !cfg.Enabled
	return &AliyunSMSClient{
		cfg:        cfg,
		endpoint:   defaultAliyunSMSEndpoint,
		mockMode:   effectiveMock,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// WithEndpoint overrides the Aliyun SMS API endpoint (primarily for tests).
func (c *AliyunSMSClient) WithEndpoint(endpoint string) *AliyunSMSClient {
	if strings.TrimSpace(endpoint) != "" {
		c.endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	}
	return c
}

// WithHTTPClient overrides the underlying HTTP client.
func (c *AliyunSMSClient) WithHTTPClient(hc *http.Client) *AliyunSMSClient {
	if hc != nil {
		c.httpClient = hc
	}
	return c
}

// MockSent returns a snapshot of codes dispatched while running in mock mode.
func (c *AliyunSMSClient) MockSent() []SentSMSRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]SentSMSRecord, len(c.mockSent))
	copy(out, c.mockSent)
	return out
}

// LastReceipt returns the latest non-sensitive gateway response metadata (Code, RequestId, BizId).
func (c *AliyunSMSClient) LastReceipt() SMSReceipt {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastReceipt
}

// SendCode delivers a 6-digit verification code via Aliyun SMS OpenAPI v3 or records it in mock mode.
func (c *AliyunSMSClient) SendCode(ctx context.Context, phone, templateCode, code string) error {
	if c.mockMode {
		c.mu.Lock()
		c.mockSent = append(c.mockSent, SentSMSRecord{
			Phone:        phone,
			TemplateCode: templateCode,
			Code:         code,
			SentAt:       time.Now().UTC(),
		})
		c.mu.Unlock()
		return nil
	}

	req, err := c.buildSignedRequest(ctx, phone, templateCode, code, time.Now().UTC(), randomNonceHex())
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("aliyun sms request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return fmt.Errorf("read aliyun sms response: %w", err)
	}
	var parsed struct {
		Code      string `json:"Code"`
		Message   string `json:"Message"`
		RequestID string `json:"RequestId"`
		BizID     string `json:"BizId"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("decode aliyun sms response (status %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 300 || parsed.Code != "OK" {
		return fmt.Errorf("aliyun sms error status=%d code=%s message=%s requestId=%s", resp.StatusCode, parsed.Code, parsed.Message, parsed.RequestID)
	}
	c.mu.Lock()
	c.lastReceipt = SMSReceipt{
		Code:      parsed.Code,
		Message:   parsed.Message,
		RequestID: parsed.RequestID,
		BizID:     parsed.BizID,
	}
	c.mu.Unlock()
	return nil
}

func (c *AliyunSMSClient) buildSignedRequest(ctx context.Context, phone, templateCode, code string, now time.Time, nonce string) (*http.Request, error) {
	parsedURL, err := url.Parse(c.endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid sms endpoint: %w", err)
	}

	tplParam, _ := json.Marshal(map[string]string{"code": code})
	params := url.Values{
		"PhoneNumbers":  {phone},
		"SignName":      {c.cfg.SignName},
		"TemplateCode":  {templateCode},
		"TemplateParam": {string(tplParam)},
	}
	canonicalQuery := encodeAliyunQuery(params)
	fullURL := c.endpoint + "/?" + canonicalQuery

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(nil))
	if err != nil {
		return nil, err
	}

	dateStr := now.UTC().Format("2006-01-02T15:04:05Z")
	req.Header.Set("host", parsedURL.Host)
	req.Header.Set("x-acs-action", aliyunSMSAction)
	req.Header.Set("x-acs-version", aliyunSMSVersion)
	req.Header.Set("x-acs-date", dateStr)
	req.Header.Set("x-acs-signature-nonce", nonce)
	req.Header.Set("x-acs-content-sha256", emptyBodySHA256)

	signedHeaders, canonicalHeaders := buildCanonicalHeaders(req.Header)
	canonicalReq := strings.Join([]string{
		http.MethodPost,
		"/",
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		emptyBodySHA256,
	}, "\n")

	reqHash := sha256Hex([]byte(canonicalReq))
	stringToSign := "ACS3-HMAC-SHA256\n" + reqHash
	signature := hmacSHA256Hex(c.cfg.AccessKeySecret, stringToSign)

	req.Header.Set("Authorization", fmt.Sprintf(
		"ACS3-HMAC-SHA256 Credential=%s,SignedHeaders=%s,Signature=%s",
		c.cfg.AccessKeyID, signedHeaders, signature,
	))
	return req, nil
}

func buildCanonicalHeaders(h http.Header) (string, string) {
	keys := make([]string, 0, len(h))
	vals := make(map[string]string, len(h))
	for k, v := range h {
		lk := strings.ToLower(k)
		if lk == "host" || lk == "content-type" || strings.HasPrefix(lk, "x-acs-") {
			keys = append(keys, lk)
			vals[lk] = strings.TrimSpace(strings.Join(v, ","))
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte(':')
		b.WriteString(vals[k])
		b.WriteByte('\n')
	}
	return strings.Join(keys, ";"), b.String()
}

func encodeAliyunQuery(v url.Values) string {
	encoded := v.Encode()
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")
	return strings.ReplaceAll(encoded, "%7E", "~")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256Hex(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomNonceHex() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
