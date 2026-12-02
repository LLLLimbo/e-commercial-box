package ozon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func makeTestPNG(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// buildJPEGWithExifOrientation generates a JPEG with an APP1 EXIF Orientation tag (1..8).
func buildJPEGWithExifOrientation(w, h int, orient uint16) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	var raw bytes.Buffer
	_ = jpeg.Encode(&raw, img, &jpeg.Options{Quality: 95})
	jb := raw.Bytes()

	// Build minimal TIFF EXIF APP1 block (little endian)
	var tiff bytes.Buffer
	tiff.WriteString("Exif\x00\x00")
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(1)) // 1 IFD entry
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112)) // Orientation
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3))      // SHORT
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))      // count
	_ = binary.Write(&tiff, binary.LittleEndian, orient)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0)) // pad to 4 bytes
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0)) // next IFD

	app1Len := uint16(tiff.Len() + 2)
	var out bytes.Buffer
	out.Write(jb[:2]) // SOI FF D8
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, app1Len)
	out.Write(tiff.Bytes())
	out.Write(jb[2:])
	return out.Bytes()
}

func TestNormalizeImageScaleExifAndSHA256(t *testing.T) {
	// 1. Scale down 3200x2400 -> 1600x1200 PNG
	big := makeTestPNG(3200, 2400, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	norm, err := NormalizeImage(big, DefaultMaxImageDim)
	if err != nil {
		t.Fatalf("NormalizeImage: %v", err)
	}
	if norm.Width != 1600 || norm.Height != 1200 || len(norm.SHA256) != 64 || norm.MimeType != "image/png" {
		t.Fatalf("unexpected normalized dims/hash: %+v", norm)
	}

	// 2. EXIF orientation 6 (90 CW) on 200x100 -> 100x200
	jb := buildJPEGWithExifOrientation(200, 100, 6)
	oriented, err := NormalizeImage(jb, DefaultMaxImageDim)
	if err != nil {
		t.Fatalf("NormalizeImage exif: %v", err)
	}
	if oriented.Width != 100 || oriented.Height != 200 {
		t.Fatalf("expected EXIF 6 rotated dims 100x200, got %dx%d", oriented.Width, oriented.Height)
	}
}

func TestCropNormalizedAndInspect3x4(t *testing.T) {
	img3x4 := makeTestPNG(300, 400, color.RGBA{G: 200, A: 255})
	meta, err := InspectImage(img3x4)
	if err != nil || !meta.RatioValid || meta.Width != 300 || meta.Height != 400 {
		t.Fatalf("expected valid 3:4, got %+v err=%v", meta, err)
	}

	imgBad := makeTestPNG(300, 300, color.RGBA{G: 200, A: 255})
	metaBad, err := InspectImage(imgBad)
	if err != nil || metaBad.RatioValid {
		t.Fatalf("expected ratioValid=false for 300x300, got %+v err=%v", metaBad, err)
	}

	// Valid crop (>=32px)
	cropped, err := CropNormalized(img3x4, ReferenceCrop{AssetID: "a1", X: 0.1, Y: 0.1, Width: 0.5, Height: 0.5})
	if err != nil {
		t.Fatalf("CropNormalized valid: %v", err)
	}
	cMeta, _ := InspectImage(cropped)
	if cMeta.Width != 150 || cMeta.Height != 200 {
		t.Fatalf("expected 150x200 crop, got %dx%d", cMeta.Width, cMeta.Height)
	}

	// Too small crop (<32px) must be discarded with ErrCropTooSmall
	_, err = CropNormalized(img3x4, ReferenceCrop{AssetID: "a1", X: 0, Y: 0, Width: 0.05, Height: 0.05})
	if !errors.Is(err, ErrCropTooSmall) {
		t.Fatalf("expected ErrCropTooSmall, got %v", err)
	}
}
