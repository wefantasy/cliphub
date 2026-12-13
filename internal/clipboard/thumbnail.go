package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const defaultMaxThumbSize = 320

// ProcessImage decodes PNG, JPEG, GIF, TIFF, WebP, or BMP image bytes, normalizes
// the full-resolution image to PNG, and generates an aspect-ratio-preserving PNG
// thumbnail when either dimension exceeds maxThumbSize.
func ProcessImage(raw []byte, maxThumbSize int) (pngBytes []byte, thumbBytes []byte, width int, height int, format string, err error) {
	if len(raw) == 0 {
		return nil, nil, 0, 0, "", errors.New("empty image payload")
	}

	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, 0, 0, "", fmt.Errorf("decode image: %w", err)
	}

	bounds := img.Bounds()
	width = bounds.Dx()
	height = bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, nil, 0, 0, format, fmt.Errorf("invalid image dimensions %dx%d", width, height)
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return nil, nil, 0, 0, format, fmt.Errorf("encode png: %w", err)
	}
	pngBytes = pngBuf.Bytes()

	if maxThumbSize <= 0 {
		maxThumbSize = defaultMaxThumbSize
	}

	if width <= maxThumbSize && height <= maxThumbSize {
		return pngBytes, pngBytes, width, height, format, nil
	}

	thumbW, thumbH := fitWithin(width, height, maxThumbSize)
	dst := image.NewNRGBA(image.Rect(0, 0, thumbW, thumbH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, xdraw.Over, nil)

	var thumbBuf bytes.Buffer
	if err := png.Encode(&thumbBuf, dst); err != nil {
		return nil, nil, 0, 0, format, fmt.Errorf("encode thumbnail png: %w", err)
	}

	return pngBytes, thumbBuf.Bytes(), width, height, format, nil
}

func fitWithin(width, height, maxDim int) (int, int) {
	if width >= height {
		scale := float64(maxDim) / float64(width)
		h := int(math.Round(float64(height) * scale))
		if h < 1 {
			h = 1
		}
		return maxDim, h
	}
	scale := float64(maxDim) / float64(height)
	w := int(math.Round(float64(width) * scale))
	if w < 1 {
		w = 1
	}
	return w, maxDim
}
