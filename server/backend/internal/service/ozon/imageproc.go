package ozon

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/http"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	DefaultMaxImageDim = 1600
	MinCropPixels      = 32
)

var (
	ErrCropTooSmall = errors.New("crop dimensions are smaller than 32px")
	ErrInvalidCrop  = errors.New("crop coordinates are out of [0..1] bounds")
)

// NormalizedImage holds an EXIF-oriented, bounded PNG image with its SHA-256 digest.
type NormalizedImage struct {
	Bytes    []byte
	Width    int
	Height   int
	SHA256   string
	MimeType string
}

// ImageMeta summarizes decoded dimensions, 3:4 validity, MIME type, and SHA-256.
type ImageMeta struct {
	Width      int
	Height     int
	RatioValid bool
	MimeType   string
	SHA256     string
}

// InspectImage decodes image headers, checks exact 3:4 aspect ratio, and computes SHA-256.
func InspectImage(raw []byte) (ImageMeta, error) {
	if len(raw) == 0 {
		return ImageMeta{}, fmt.Errorf("empty image payload")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return ImageMeta{}, fmt.Errorf("decode image config: %w", err)
	}
	sum := sha256.Sum256(raw)
	mime := "image/" + format
	if format == "" {
		mime = http.DetectContentType(raw)
	}
	return ImageMeta{
		Width:      cfg.Width,
		Height:     cfg.Height,
		RatioValid: cfg.Width > 0 && cfg.Height > 0 && cfg.Width*4 == cfg.Height*3,
		MimeType:   mime,
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}

// NormalizeImage applies EXIF auto-orientation, scales proportionally within maxDim x maxDim, and encodes PNG + SHA256.
func NormalizeImage(raw []byte, maxDim int) (NormalizedImage, error) {
	if maxDim <= 0 {
		maxDim = DefaultMaxImageDim
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return NormalizedImage{}, fmt.Errorf("decode image: %w", err)
	}
	if orient := readExifOrientation(raw); orient > 1 {
		img = applyOrientation(img, orient)
	}
	img = scaleInside(img, maxDim)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return NormalizedImage{}, fmt.Errorf("encode png: %w", err)
	}
	outBytes := buf.Bytes()
	sum := sha256.Sum256(outBytes)
	b := img.Bounds()
	return NormalizedImage{
		Bytes:    outBytes,
		Width:    b.Dx(),
		Height:   b.Dy(),
		SHA256:   hex.EncodeToString(sum[:]),
		MimeType: "image/png",
	}, nil
}

// CropNormalized crops an image by [0..1] normalized coordinates, discarding crops smaller than 32x32 px.
func CropNormalized(raw []byte, crop ReferenceCrop) ([]byte, error) {
	if !validCropBounds(crop) {
		return nil, ErrInvalidCrop
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image for crop: %w", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	left := int(math.Floor(crop.X * float64(w)))
	top := int(math.Floor(crop.Y * float64(h)))
	right := minInt(w, int(math.Ceil((crop.X+crop.Width)*float64(w))))
	bottom := minInt(h, int(math.Ceil((crop.Y+crop.Height)*float64(h))))
	if right-left < MinCropPixels || bottom-top < MinCropPixels {
		return nil, ErrCropTooSmall
	}

	dst := image.NewRGBA(image.Rect(0, 0, right-left, bottom-top))
	srcRect := image.Rect(b.Min.X+left, b.Min.Y+top, b.Min.X+right, b.Min.Y+bottom)
	draw.Copy(dst, image.Point{}, img, srcRect, draw.Src, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, fmt.Errorf("encode cropped png: %w", err)
	}
	return buf.Bytes(), nil
}

func scaleInside(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	scale := math.Min(float64(maxDim)/float64(w), float64(maxDim)/float64(h))
	nw := maxInt(1, int(math.Round(float64(w)*scale)))
	nh := maxInt(1, int(math.Round(float64(h)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}
