package provider

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// ToDataURL converts an ImageInput to a data:image/...;base64,... string or returns its URL.
func (img ImageInput) ToDataURL() (string, error) {
	if strings.TrimSpace(img.DataURL) != "" {
		return img.DataURL, nil
	}
	if len(img.Bytes) > 0 {
		mime := img.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(img.Bytes)), nil
	}
	if strings.TrimSpace(img.URL) != "" {
		return img.URL, nil
	}
	return "", fmt.Errorf("empty image input")
}

// ToInlineData extracts MIME type and base64 string from ImageInput (requires bytes or data URL).
func (img ImageInput) ToInlineData() (mimeType string, b64 string, err error) {
	if len(img.Bytes) > 0 {
		mime := img.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return mime, base64.StdEncoding.EncodeToString(img.Bytes), nil
	}
	if strings.HasPrefix(img.DataURL, "data:") {
		idx := strings.Index(img.DataURL, ";base64,")
		if idx > 5 {
			return img.DataURL[5:idx], img.DataURL[idx+8:], nil
		}
	}
	return "", "", fmt.Errorf("image input has no inline base64 or bytes")
}

// ToRawBytes decodes inline bytes or base64 DataURL into raw bytes and MIME type.
func (img ImageInput) ToRawBytes() ([]byte, string, error) {
	if len(img.Bytes) > 0 {
		mime := img.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return img.Bytes, mime, nil
	}
	mime, b64, err := img.ToInlineData()
	if err != nil {
		return nil, "", err
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, "", fmt.Errorf("decode base64 image: %w", err)
	}
	return raw, mime, nil
}
