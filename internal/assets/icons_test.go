package assets

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func decodePNGNRGBA(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return out
}

func TestAppIcons(t *testing.T) {
	macImg := decodePNGNRGBA(t, AppIconForOS("darwin"))
	if macImg.Bounds().Dx() != 512 || macImg.Bounds().Dy() != 512 {
		t.Fatalf("darwin app icon size = %dx%d, want 512x512", macImg.Bounds().Dx(), macImg.Bounds().Dy())
	}
	var hasOpaque, hasTransparent bool
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			a := macImg.NRGBAAt(x, y).A
			if a == 255 {
				hasOpaque = true
			} else if a == 0 {
				hasTransparent = true
			}
		}
	}
	if !hasOpaque || !hasTransparent {
		t.Fatalf("darwin app icon alpha check failed: hasOpaque=%v hasTransparent=%v", hasOpaque, hasTransparent)
	}

	for _, goos := range []string{"windows", "linux"} {
		img := decodePNGNRGBA(t, AppIconForOS(goos))
		if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Fatalf("%s app icon size = %dx%d, want 256x256", goos, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}

func TestMacTemplateTrayIcons(t *testing.T) {
	if !IsTemplateTrayOS("darwin") {
		t.Fatal("IsTemplateTrayOS(darwin) = false, want true")
	}
	if IsTemplateTrayOS("windows") || IsTemplateTrayOS("linux") {
		t.Fatal("IsTemplateTrayOS(windows/linux) = true, want false")
	}

	normal := decodePNGNRGBA(t, TrayIconForOS("darwin", false))
	incog := decodePNGNRGBA(t, TrayIconForOS("darwin", true))

	checkTemplate := func(name string, img *image.NRGBA) uint8 {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w != 44 || h != 44 {
			t.Fatalf("%s size = %dx%d, want 44x44", name, w, h)
		}
		var maxAlpha uint8
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := img.NRGBAAt(x, y)
				if x < 3 || x >= w-3 || y < 3 || y >= h-3 {
					if c.A != 0 {
						t.Fatalf("%s outer 3px margin pixel (%d,%d) has alpha=%d, want 0", name, x, y, c.A)
					}
				}
				if c.A > 0 {
					if c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("%s pixel (%d,%d) has non-black RGB (%d,%d,%d), want (0,0,0)", name, x, y, c.R, c.G, c.B)
					}
					if c.A > maxAlpha {
						maxAlpha = c.A
					}
				}
			}
		}
		return maxAlpha
	}

	normalMax := checkTemplate("normal", normal)
	incogMax := checkTemplate("incognito", incog)

	if normalMax < 240 {
		t.Fatalf("normal template max alpha = %d, want >= 240", normalMax)
	}
	if incogMax < 80 || incogMax > 140 {
		t.Fatalf("incognito template max alpha = %d, want in [80, 140]", incogMax)
	}
	if incogMax >= normalMax {
		t.Fatalf("incognito max alpha (%d) >= normal max alpha (%d)", incogMax, normalMax)
	}
}

func TestWindowsTrayICO(t *testing.T) {
	wantSizes := []int{48, 32, 24, 20, 16}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"normal", TrayIconForOS("windows", false)},
		{"incognito", TrayIconForOS("windows", true)},
	} {
		data := tc.data
		if len(data) < 6 {
			t.Fatalf("%s ICO too short: %d", tc.name, len(data))
		}
		if data[0] != 0 || data[1] != 0 || data[2] != 1 || data[3] != 0 {
			t.Fatalf("%s ICO invalid header: %v", tc.name, data[:4])
		}
		count := int(binary.LittleEndian.Uint16(data[4:6]))
		if count != len(wantSizes) {
			t.Fatalf("%s ICO count = %d, want %d", tc.name, count, len(wantSizes))
		}
		for i, wantSize := range wantSizes {
			entry := data[6+16*i : 6+16*(i+1)]
			w := int(entry[0])
			h := int(entry[1])
			if w != wantSize || h != wantSize {
				t.Fatalf("%s ICO entry %d size = %dx%d, want %dx%d", tc.name, i, w, h, wantSize, wantSize)
			}
			sz := int(binary.LittleEndian.Uint32(entry[8:12]))
			off := int(binary.LittleEndian.Uint32(entry[12:16]))
			if off+sz > len(data) {
				t.Fatalf("%s ICO entry %d out of bounds", tc.name, i)
			}
			frame, err := png.Decode(bytes.NewReader(data[off : off+sz]))
			if err != nil {
				t.Fatalf("%s ICO entry %d png.Decode: %v", tc.name, i, err)
			}
			if frame.Bounds().Dx() != wantSize || frame.Bounds().Dy() != wantSize {
				t.Fatalf("%s ICO entry %d decoded size = %dx%d, want %dx%d", tc.name, i, frame.Bounds().Dx(), frame.Bounds().Dy(), wantSize, wantSize)
			}
		}
	}
}

func TestLinuxTrayPNG(t *testing.T) {
	normal := decodePNGNRGBA(t, TrayIconForOS("linux", false))
	incog := decodePNGNRGBA(t, TrayIconForOS("linux", true))

	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("linux normal tray size = %dx%d, want 64x64", normal.Bounds().Dx(), normal.Bounds().Dy())
	}
	if incog.Bounds().Dx() != 64 || incog.Bounds().Dy() != 64 {
		t.Fatalf("linux incognito tray size = %dx%d, want 64x64", incog.Bounds().Dx(), incog.Bounds().Dy())
	}

	var hasColorful bool
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			cn := normal.NRGBAAt(x, y)
			if cn.A > 0 {
				d1 := int(cn.R) - int(cn.G)
				d2 := int(cn.G) - int(cn.B)
				d3 := int(cn.R) - int(cn.B)
				if d1 < 0 {
					d1 = -d1
				}
				if d2 < 0 {
					d2 = -d2
				}
				if d3 < 0 {
					d3 = -d3
				}
				if d1 > 50 || d2 > 50 || d3 > 50 {
					hasColorful = true
				}
			}

			ci := incog.NRGBAAt(x, y)
			if ci.A > 0 && (ci.R != ci.G || ci.G != ci.B) {
				t.Fatalf("linux incognito pixel (%d,%d) not grayscale: (%d,%d,%d)", x, y, ci.R, ci.G, ci.B)
			}
		}
	}
	if !hasColorful {
		t.Fatal("linux normal tray icon lacks colorful pixels")
	}
}
