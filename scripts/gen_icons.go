//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"

	xdraw "golang.org/x/image/draw"
)

func main() {
	srcPath := flag.String("src", "logo.png", "source PNG path")
	previewPath := flag.String("preview", "", "optional composite preview PNG output path")
	flag.Parse()

	src, err := loadAndNormalize(*srcPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gen_icons: load source: %v\n", err)
		os.Exit(1)
	}
	monoSrc := toMonochromeBlack(src)

	// 1. Wails v3 build/packaging assets
	appIcon1024 := renderSquare(src, 1024, 0.08)
	if err := writePNG("build/appicon.png", appIcon1024); err != nil {
		fatalf("write build/appicon.png: %v", err)
	}

	icnsFrames := map[int]*image.NRGBA{
		1024: renderSquare(src, 1024, 0.10),
		512:  renderSquare(src, 512, 0.10),
		256:  renderSquare(src, 256, 0.10),
		128:  renderSquare(src, 128, 0.10),
		64:   renderSquare(src, 64, 0.10),
		32:   renderSquare(src, 32, 0.10),
	}
	icnsBytes, err := encodeICNS(icnsFrames)
	if err != nil {
		fatalf("encode build/darwin/icons.icns: %v", err)
	}
	if err := writeBytes("build/darwin/icons.icns", icnsBytes); err != nil {
		fatalf("write build/darwin/icons.icns: %v", err)
	}

	winBuildSizes := []int{256, 128, 64, 48, 32, 16}
	winBuildFrames := make(map[int]*image.NRGBA, len(winBuildSizes))
	for _, s := range winBuildSizes {
		pad := 0.04
		if s <= 24 {
			pad = 0.0
		}
		winBuildFrames[s] = renderSquare(src, s, pad)
	}
	winBuildICO, err := encodeICO(winBuildFrames, winBuildSizes)
	if err != nil {
		fatalf("encode build/windows/icon.ico: %v", err)
	}
	if err := writeBytes("build/windows/icon.ico", winBuildICO); err != nil {
		fatalf("write build/windows/icon.ico: %v", err)
	}

	// 2. Embedded Go runtime icons
	appIcon512 := renderSquare(src, 512, 0.08)
	appIcon256 := renderSquare(src, 256, 0.04)
	trayDarwin := renderMacTemplate(monoSrc, 44, 0.09, 1.0)
	trayDarwinIncog := renderMacTemplate(monoSrc, 44, 0.09, 0.45)

	trayWinSizes := []int{48, 32, 24, 20, 16}
	trayWinFrames := make(map[int]*image.NRGBA, len(trayWinSizes))
	trayWinIncogFrames := make(map[int]*image.NRGBA, len(trayWinSizes))
	for _, s := range trayWinSizes {
		pad := 0.02
		if s <= 24 {
			pad = 0.0
		}
		frame := renderSquare(src, s, pad)
		trayWinFrames[s] = frame
		trayWinIncogFrames[s] = toIncognitoMuted(frame)
	}
	trayWinICO, err := encodeICO(trayWinFrames, trayWinSizes)
	if err != nil {
		fatalf("encode tray-windows.ico: %v", err)
	}
	trayWinIncogICO, err := encodeICO(trayWinIncogFrames, trayWinSizes)
	if err != nil {
		fatalf("encode tray-windows-incognito.ico: %v", err)
	}

	trayLinux := renderSquare(src, 64, 0.06)
	trayLinuxIncog := toIncognitoMuted(trayLinux)

	for path, img := range map[string]*image.NRGBA{
		"internal/assets/icons/app-icon-512.png":                  appIcon512,
		"internal/assets/icons/app-icon-256.png":                  appIcon256,
		"internal/assets/icons/tray-darwin-template.png":          trayDarwin,
		"internal/assets/icons/tray-darwin-template-incognito.png": trayDarwinIncog,
		"internal/assets/icons/tray-linux.png":                    trayLinux,
		"internal/assets/icons/tray-linux-incognito.png":          trayLinuxIncog,
	} {
		if err := writePNG(path, img); err != nil {
			fatalf("write %s: %v", path, err)
		}
	}
	if err := writeBytes("internal/assets/icons/tray-windows.ico", trayWinICO); err != nil {
		fatalf("write tray-windows.ico: %v", err)
	}
	if err := writeBytes("internal/assets/icons/tray-windows-incognito.ico", trayWinIncogICO); err != nil {
		fatalf("write tray-windows-incognito.ico: %v", err)
	}

	// 3. Frontend assets
	logo128 := renderSquare(src, 128, 0.04)
	logo64 := renderSquare(src, 64, 0.04)
	favicon32 := renderSquare(src, 32, 0.03)
	favicon16 := renderSquare(src, 16, 0.0)
	favicon48 := renderSquare(src, 48, 0.03)

	faviconICO, err := encodeICO(map[int]*image.NRGBA{
		48: favicon48,
		32: favicon32,
		16: favicon16,
	}, []int{48, 32, 16})
	if err != nil {
		fatalf("encode frontend/public/favicon.ico: %v", err)
	}

	for path, img := range map[string]*image.NRGBA{
		"frontend/src/assets/logo-128.png":    logo128,
		"frontend/src/assets/logo-64.png":     logo64,
		"frontend/public/favicon-32x32.png":   favicon32,
		"frontend/public/favicon-16x16.png":   favicon16,
	} {
		if err := writePNG(path, img); err != nil {
			fatalf("write %s: %v", path, err)
		}
	}
	if err := writeBytes("frontend/public/favicon.ico", faviconICO); err != nil {
		fatalf("write frontend/public/favicon.ico: %v", err)
	}

	if *previewPath != "" {
		sheet := buildPreviewSheet([]*image.NRGBA{
			logo128,
			logo64,
			trayLinux,
			trayLinuxIncog,
			trayDarwin,
			trayDarwinIncog,
			favicon32,
			favicon16,
		}, []bool{
			false,
			false,
			false,
			false,
			true,
			true,
			false,
			false,
		})
		if err := writePNG(*previewPath, sheet); err != nil {
			fatalf("write preview %s: %v", *previewPath, err)
		}
	}

	fmt.Println("gen_icons: generated all icon assets successfully")
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gen_icons: "+format+"\n", args...)
	os.Exit(1)
}

func loadAndNormalize(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	decoded, err := png.Decode(f)
	if err != nil {
		return nil, err
	}

	bounds := decoded.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), decoded, bounds.Min, draw.Src)

	w, h := nrgba.Bounds().Dx(), nrgba.Bounds().Dy()
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if nrgba.NRGBAAt(x, y).A > 0 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil, fmt.Errorf("source image %q is completely transparent", path)
	}

	bboxW := maxX - minX + 1
	bboxH := maxY - minY + 1
	side := max(bboxW, bboxH)

	square := image.NewNRGBA(image.Rect(0, 0, side, side))
	offsetX := (side - bboxW) / 2
	offsetY := (side - bboxH) / 2
	srcRect := image.Rect(minX, minY, maxX+1, maxY+1)
	dstRect := image.Rect(offsetX, offsetY, offsetX+bboxW, offsetY+bboxH)
	draw.Draw(square, dstRect, nrgba, srcRect.Min, draw.Src)
	return square, nil
}

func renderSquare(src *image.NRGBA, size int, padRatio float64) *image.NRGBA {
	pad := int(math.Round(float64(size) * padRatio))
	inner := size - 2*pad
	if inner < 1 {
		inner = 1
		pad = (size - 1) / 2
	}

	premul := image.NewRGBA(image.Rect(0, 0, size, size))
	dstRect := image.Rect(pad, pad, pad+inner, pad+inner)
	xdraw.CatmullRom.Scale(premul, dstRect, src, src.Bounds(), xdraw.Over, nil)

	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(out, out.Bounds(), premul, premul.Bounds().Min, draw.Src)
	return out
}

func toMonochromeBlack(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			a := src.NRGBAAt(x, y).A
			out.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: a})
		}
	}
	return out
}

func renderMacTemplate(monoSrc *image.NRGBA, size int, padRatio float64, alphaScale float64) *image.NRGBA {
	out := renderSquare(monoSrc, size, padRatio)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := out.NRGBAAt(x, y)
			if c.A == 0 {
				out.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			scaled := int(math.Round(float64(c.A) * alphaScale))
			if scaled < 0 {
				scaled = 0
			} else if scaled > 255 {
				scaled = 255
			}
			out.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(scaled)})
		}
	}
	return out
}

func toIncognitoMuted(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			lum := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
			if lum < 105 {
				lum = 105
			} else if lum > 155 {
				lum = 155
			}
			gray := uint8(math.Round(lum))
			alpha := uint8(math.Round(float64(c.A) * 0.75))
			out.SetNRGBA(x, y, color.NRGBA{R: gray, G: gray, B: gray, A: alpha})
		}
	}
	return out
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeICO(frames map[int]*image.NRGBA, sizes []int) ([]byte, error) {
	if len(sizes) == 0 || len(sizes) > math.MaxUint16 {
		return nil, fmt.Errorf("invalid ICO frame count %d", len(sizes))
	}
	ordered := slices.Clone(sizes)
	slices.SortFunc(ordered, func(a, b int) int { return b - a })

	var out bytes.Buffer
	out.Write(make([]byte, 6+16*len(ordered)))
	binary.LittleEndian.PutUint16(out.Bytes()[2:4], 1)
	binary.LittleEndian.PutUint16(out.Bytes()[4:6], uint16(len(ordered)))

	for i, size := range ordered {
		if size < 1 || size > 256 {
			return nil, fmt.Errorf("ICO size out of range: %d", size)
		}
		frame, ok := frames[size]
		if !ok {
			return nil, fmt.Errorf("missing ICO frame for size %d", size)
		}
		payload, err := encodePNG(frame)
		if err != nil {
			return nil, err
		}
		offset := out.Len()
		out.Write(payload)
		entry := out.Bytes()[6+16*i : 6+16*(i+1)]
		entry[0] = byte(size % 256)
		entry[1] = byte(size % 256)
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(payload)))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(offset))
	}
	return out.Bytes(), nil
}

func encodeICNS(frames map[int]*image.NRGBA) ([]byte, error) {
	specs := []struct {
		size  int
		types []string
	}{
		{1024, []string{"ic10"}},
		{512, []string{"ic14", "ic09"}},
		{256, []string{"ic13", "ic08"}},
		{128, []string{"ic07"}},
		{64, []string{"ic12"}},
		{32, []string{"ic11"}},
	}

	var out bytes.Buffer
	out.WriteString("icns")
	out.Write(make([]byte, 4))

	for _, spec := range specs {
		frame, ok := frames[spec.size]
		if !ok {
			continue
		}
		payload, err := encodePNG(frame)
		if err != nil {
			return nil, err
		}
		for _, kind := range spec.types {
			out.WriteString(kind)
			var length [4]byte
			binary.BigEndian.PutUint32(length[:], uint32(len(payload)+8))
			out.Write(length[:])
			out.Write(payload)
		}
	}
	binary.BigEndian.PutUint32(out.Bytes()[4:8], uint32(out.Len()))
	return out.Bytes(), nil
}

func writePNG(path string, img image.Image) error {
	b, err := encodePNG(img)
	if err != nil {
		return err
	}
	return writeBytes(path, b)
}

func writeBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func buildPreviewSheet(icons []*image.NRGBA, isTemplate []bool) *image.NRGBA {
	const width, height = 760, 260
	const bandH = height / 2
	sheet := image.NewNRGBA(image.Rect(0, 0, width, height))

	draw.Draw(sheet, image.Rect(0, 0, width, bandH), &image.Uniform{C: color.NRGBA{R: 0xf5, G: 0xf5, B: 0xf5, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(sheet, image.Rect(0, bandH, width, height), &image.Uniform{C: color.NRGBA{R: 0x1c, G: 0x1c, B: 0x1c, A: 255}}, image.Point{}, draw.Src)

	x := 28
	const gap = 28
	for i, ic := range icons {
		iw, ih := ic.Bounds().Dx(), ic.Bounds().Dy()
		topY := (bandH - ih) / 2
		draw.Draw(sheet, image.Rect(x, topY, x+iw, topY+ih), ic, image.Point{}, draw.Over)

		darkIcon := ic
		if isTemplate[i] {
			darkIcon = tintWhite(ic)
		}
		botY := bandH + (bandH-ih)/2
		draw.Draw(sheet, image.Rect(x, botY, x+iw, botY+ih), darkIcon, image.Point{}, draw.Over)
		x += iw + gap
	}
	return sheet
}

func tintWhite(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			a := src.NRGBAAt(x, y).A
			if a > 0 {
				out.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: a})
			}
		}
	}
	return out
}
