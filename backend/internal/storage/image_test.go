package storage

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func makeSyntheticPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 180, B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestProcessToJPEG1024(t *testing.T) {
	// 2000x1000 downscales to 1024x512
	large := makeSyntheticPNG(2000, 1000)
	outLarge, err := ProcessToJPEG1024(bytes.NewReader(large))
	if err != nil {
		t.Fatalf("unexpected error processing large image: %v", err)
	}
	cfgLarge, err := jpeg.DecodeConfig(bytes.NewReader(outLarge))
	if err != nil {
		t.Fatalf("output is not valid JPEG: %v", err)
	}
	if cfgLarge.Width != 1024 || cfgLarge.Height != 512 {
		t.Fatalf("got %dx%d, want 1024x512", cfgLarge.Width, cfgLarge.Height)
	}

	// 800x600 is not upscaled
	small := makeSyntheticPNG(800, 600)
	outSmall, err := ProcessToJPEG1024(bytes.NewReader(small))
	if err != nil {
		t.Fatalf("unexpected error processing small image: %v", err)
	}
	cfgSmall, err := jpeg.DecodeConfig(bytes.NewReader(outSmall))
	if err != nil {
		t.Fatalf("output is not valid JPEG: %v", err)
	}
	if cfgSmall.Width != 800 || cfgSmall.Height != 600 {
		t.Fatalf("got %dx%d, want 800x600", cfgSmall.Width, cfgSmall.Height)
	}
}
