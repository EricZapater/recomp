package storage

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxImageDimension = 1024
	jpegQuality       = 82
)

// ProcessToJPEG1024 decodes JPEG, PNG, or WebP input, downscales it so the longest side is at most 1024px, and encodes it as JPEG (quality 82).
func ProcessToJPEG1024(r io.Reader) ([]byte, error) {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("format d'imatge no suportat o corrupte: %w", err)
	}

	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("dimensions d'imatge no vàlides")
	}

	dstImg := src
	longest := w
	if h > longest {
		longest = h
	}
	if longest > maxImageDimension {
		scale := float64(maxImageDimension) / float64(longest)
		newW := int(math.Round(float64(w) * scale))
		newH := int(math.Round(float64(h) * scale))
		if newW < 1 {
			newW = 1
		}
		if newH < 1 {
			newH = 1
		}
		resized := image.NewRGBA(image.Rect(0, 0, newW, newH))
		draw.CatmullRom.Scale(resized, resized.Bounds(), src, bounds, draw.Over, nil)
		dstImg = resized
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dstImg, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("error codificant JPEG: %w", err)
	}
	return buf.Bytes(), nil
}
