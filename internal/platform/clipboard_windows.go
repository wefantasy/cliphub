//go:build windows

package platform

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/wefantasy/cliphub/internal/domain"
)

const (
	cfUnicodeText = 13
	cfDIB         = 8
	cfHDROP       = 15

	gmemMoveable = 0x0002
	gmemZeroInit = 0x0040

	processQueryLimitedInformation = 0x1000
)

var (
	user32DLL   = windows.NewLazySystemDLL("user32.dll")
	kernel32DLL = windows.NewLazySystemDLL("kernel32.dll")
	shell32DLL  = windows.NewLazySystemDLL("shell32.dll")

	procOpenClipboard               = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard              = user32DLL.NewProc("CloseClipboard")
	procEmptyClipboard              = user32DLL.NewProc("EmptyClipboard")
	procGetClipboardData            = user32DLL.NewProc("GetClipboardData")
	procSetClipboardData            = user32DLL.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable  = user32DLL.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormatW    = user32DLL.NewProc("RegisterClipboardFormatW")
	procGetClipboardSequenceNumber  = user32DLL.NewProc("GetClipboardSequenceNumber")
	procGetForegroundWindow         = user32DLL.NewProc("GetForegroundWindow")
	procGetWindowTextW              = user32DLL.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId    = user32DLL.NewProc("GetWindowThreadProcessId")
	procGlobalAlloc                 = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalFree                  = kernel32DLL.NewProc("GlobalFree")
	procGlobalLock                  = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock                = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalSize                  = kernel32DLL.NewProc("GlobalSize")
	procRtlMoveMemory               = kernel32DLL.NewProc("RtlMoveMemory")
	procQueryFullProcessImageNameW  = kernel32DLL.NewProc("QueryFullProcessImageNameW")
	procDragQueryFileW              = shell32DLL.NewProc("DragQueryFileW")
)

var (
	winFormatOnce sync.Once
	cfHTMLFormat  uint32
	cfRTFFormat   uint32
	cfPNGFormat   uint32
	cfExcludeMon  uint32
	cfCanHistory  uint32
)

func initWindowsClipboardFormats() {
	winFormatOnce.Do(func() {
		cfHTMLFormat = registerWinClipboardFormat("HTML Format")
		cfRTFFormat = registerWinClipboardFormat("Rich Text Format")
		cfPNGFormat = registerWinClipboardFormat("PNG")
		cfExcludeMon = registerWinClipboardFormat("ExcludeClipboardContentFromMonitorProcessing")
		cfCanHistory = registerWinClipboardFormat("CanIncludeInClipboardHistory")
	})
}

func registerWinClipboardFormat(name string) uint32 {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	r, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(ptr)))
	return uint32(r)
}

// WindowsClipboardProvider implements ClipboardProvider using native Win32 clipboard APIs.
type WindowsClipboardProvider struct{}

// NewWindowsClipboardProvider creates a Windows clipboard provider.
func NewWindowsClipboardProvider() *WindowsClipboardProvider {
	initWindowsClipboardFormats()
	return &WindowsClipboardProvider{}
}

func (p *WindowsClipboardProvider) ReadAll(ctx context.Context) (*ClipboardPayload, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	initWindowsClipboardFormats()

	if err := openWinClipboard(ctx); err != nil {
		return nil, err
	}
	defer procCloseClipboard.Call()

	payload := &ClipboardPayload{}

	if cfExcludeMon != 0 && isWinFormatAvailable(cfExcludeMon) {
		payload.Transient = true
		payload.Concealed = true
	}
	if cfCanHistory != 0 && isWinFormatAvailable(cfCanHistory) {
		if raw, ok := readWinClipboardBytes(cfCanHistory); ok && len(raw) >= 4 {
			if binary.LittleEndian.Uint32(raw[:4]) == 0 {
				payload.Transient = true
			}
		}
	}

	// Plain UTF-16 text
	if isWinFormatAvailable(cfUnicodeText) {
		if raw, ok := readWinClipboardBytes(cfUnicodeText); ok && len(raw) >= 2 {
			payload.Text = decodeUTF16ZBytes(raw)
			if payload.Text != "" {
				payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeText)
			}
		}
	}

	// HTML Format (CF_HTML)
	if cfHTMLFormat != 0 && isWinFormatAvailable(cfHTMLFormat) {
		if raw, ok := readWinClipboardBytes(cfHTMLFormat); ok {
			htmlRaw := trimNullBytes(raw)
			if htmlRaw != "" {
				payload.HTML = ParseCFHTML(htmlRaw)
				if payload.HTML != "" {
					payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeHTML)
				}
			}
		}
	}

	// Rich Text Format
	if cfRTFFormat != 0 && isWinFormatAvailable(cfRTFFormat) {
		if raw, ok := readWinClipboardBytes(cfRTFFormat); ok {
			rtf := trimNullBytes(raw)
			if rtf != "" {
				payload.RTF = rtf
				payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeRTF)
			}
		}
	}

	// Image: prefer PNG format, fall back to CF_DIB decoded to PNG
	if cfPNGFormat != 0 && isWinFormatAvailable(cfPNGFormat) {
		if raw, ok := readWinClipboardBytes(cfPNGFormat); ok && len(raw) > 0 {
			payload.Image = raw
			payload.ImageFormat = "png"
			payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeImage)
		}
	} else if isWinFormatAvailable(cfDIB) {
		if raw, ok := readWinClipboardBytes(cfDIB); ok && len(raw) >= 40 {
			if pngBytes, err := decodeDIBToPNG(raw); err == nil && len(pngBytes) > 0 {
				payload.Image = pngBytes
				payload.ImageFormat = "png"
				payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeImage)
			}
		}
	}

	// File list (CF_HDROP)
	if isWinFormatAvailable(cfHDROP) {
		if paths := readWinHDrop(); len(paths) > 0 {
			for _, fp := range paths {
				payload.Files = append(payload.Files, buildFileEntry(fp))
			}
			if len(payload.Files) > 0 {
				payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeFiles)
			}
		}
	}

	if app, err := p.ActiveApp(ctx); err == nil && app != nil {
		payload.SourceApp = app.Identifier
		payload.SourceAppName = app.Name
		payload.SourceTitle = app.WindowTitle
	}

	return payload, nil
}

func (p *WindowsClipboardProvider) Write(ctx context.Context, payload *ClipboardPayload) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if payload == nil {
		return p.Clear(ctx)
	}
	initWindowsClipboardFormats()

	if err := openWinClipboard(ctx); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if ok, _, err := procEmptyClipboard.Call(); ok == 0 {
		return fmt.Errorf("EmptyClipboard failed: %w", err)
	}

	if payload.Text != "" {
		u16 := utf16.Encode([]rune(payload.Text + "\x00"))
		raw := make([]byte, len(u16)*2)
		for i, v := range u16 {
			binary.LittleEndian.PutUint16(raw[i*2:], v)
		}
		if err := setWinClipboardBytes(cfUnicodeText, raw); err != nil {
			return err
		}
	}

	if payload.HTML != "" && cfHTMLFormat != 0 {
		cfHTML := FormatCFHTML(payload.HTML) + "\x00"
		if err := setWinClipboardBytes(cfHTMLFormat, []byte(cfHTML)); err != nil {
			return err
		}
	}

	if payload.RTF != "" && cfRTFFormat != 0 {
		if err := setWinClipboardBytes(cfRTFFormat, []byte(payload.RTF+"\x00")); err != nil {
			return err
		}
	}

	if len(payload.Image) > 0 {
		if pngBytes, err := ensureWinPNGBytes(payload.Image); err == nil && len(pngBytes) > 0 {
			if cfPNGFormat != 0 {
				_ = setWinClipboardBytes(cfPNGFormat, pngBytes)
			}
			if dibBytes, err := encodePNGToDIB(pngBytes); err == nil && len(dibBytes) > 0 {
				_ = setWinClipboardBytes(cfDIB, dibBytes)
			}
		}
	}

	if len(payload.Files) > 0 {
		if hdropBytes := encodeHDropBytes(payload.Files); len(hdropBytes) > 0 {
			if err := setWinClipboardBytes(cfHDROP, hdropBytes); err != nil {
				return err
			}
		}
	}

	if payload.Concealed || payload.Transient {
		if cfExcludeMon != 0 {
			_ = setWinClipboardBytes(cfExcludeMon, []byte{1, 0, 0, 0})
		}
		if cfCanHistory != 0 {
			_ = setWinClipboardBytes(cfCanHistory, []byte{0, 0, 0, 0})
		}
	}

	return nil
}

func (p *WindowsClipboardProvider) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := openWinClipboard(ctx); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if ok, _, err := procEmptyClipboard.Call(); ok == 0 {
		return fmt.Errorf("EmptyClipboard failed: %w", err)
	}
	return nil
}

func (p *WindowsClipboardProvider) ChangeToken(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	seq, _, _ := procGetClipboardSequenceNumber.Call()
	return int64(uint32(seq)), nil
}

func (p *WindowsClipboardProvider) Watch(ctx context.Context, interval time.Duration) (<-chan ClipboardEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}

	lastToken, err := p.ChangeToken(ctx)
	if err != nil {
		return nil, err
	}

	ch := make(chan ClipboardEvent, 16)
	go func() {
		defer close(ch)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tok, err := p.ChangeToken(ctx)
				if err != nil || tok == lastToken {
					continue
				}
				lastToken = tok

				payload, err := p.ReadAll(ctx)
				if err != nil || payload == nil {
					continue
				}

				ev := ClipboardEvent{
					ChangeToken: tok,
					Payload:     *payload,
					Timestamp:   time.Now().UTC(),
				}
				select {
				case ch <- ev:
				case <-ctx.Done():
					return
				default:
				}
			}
		}
	}()

	return ch, nil
}

func (p *WindowsClipboardProvider) ActiveApp(ctx context.Context) (*ActiveAppInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return &ActiveAppInfo{}, nil
	}

	info := &ActiveAppInfo{Handle: uint64(hwnd)}

	titleBuf := make([]uint16, 512)
	titleLen, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	if titleLen > 0 {
		info.WindowTitle = windows.UTF16ToString(titleBuf[:titleLen])
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	info.PID = int(pid)

	if pid != 0 {
		handle, err := windows.OpenProcess(processQueryLimitedInformation, false, pid)
		if err == nil {
			defer windows.CloseHandle(handle)
			exeBuf := make([]uint16, 1024)
			size := uint32(len(exeBuf))
			ok, _, _ := procQueryFullProcessImageNameW.Call(
				uintptr(handle),
				0,
				uintptr(unsafe.Pointer(&exeBuf[0])),
				uintptr(unsafe.Pointer(&size)),
			)
			if ok != 0 && size > 0 {
				exePath := windows.UTF16ToString(exeBuf[:size])
				base := filepath.Base(exePath)
				info.Identifier = strings.ToLower(base)
				info.Name = strings.TrimSuffix(base, filepath.Ext(base))
			}
		}
	}

	return info, nil
}

func openWinClipboard(ctx context.Context) error {
	for i := 0; i < 15; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		ok, _, _ := procOpenClipboard.Call(0)
		if ok != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return errors.New("failed to open Windows clipboard")
}

func isWinFormatAvailable(format uint32) bool {
	if format == 0 {
		return false
	}
	ok, _, _ := procIsClipboardFormatAvailable.Call(uintptr(format))
	return ok != 0
}

func readWinClipboardBytes(format uint32) ([]byte, bool) {
	hMem, _, _ := procGetClipboardData.Call(uintptr(format))
	if hMem == 0 {
		return nil, false
	}
	size, _, _ := procGlobalSize.Call(hMem)
	if size == 0 {
		return nil, false
	}
	locked, _, _ := procGlobalLock.Call(hMem)
	if locked == 0 {
		return nil, false
	}
	defer procGlobalUnlock.Call(hMem)

	buf := make([]byte, size)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), locked, size)
	return buf, true
}

func setWinClipboardBytes(format uint32, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(len(data)))
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed: %w", err)
	}
	locked, _, err := procGlobalLock.Call(hMem)
	if locked == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed: %w", err)
	}
	procRtlMoveMemory.Call(locked, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	procGlobalUnlock.Call(hMem)

	res, _, err := procSetClipboardData.Call(uintptr(format), hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData(%d) failed: %w", format, err)
	}
	return nil
}

func readWinHDrop() []string {
	hDrop, _, _ := procGetClipboardData.Call(cfHDROP)
	if hDrop == 0 {
		return nil
	}
	count, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	if count == 0 {
		return nil
	}

	paths := make([]string, 0, int(count))
	for i := uintptr(0); i < count; i++ {
		need, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		if need == 0 {
			continue
		}
		buf := make([]uint16, need+1)
		n, _, _ := procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 {
			paths = append(paths, windows.UTF16ToString(buf[:n]))
		}
	}
	return paths
}

func encodeHDropBytes(files []domain.FileEntry) []byte {
	var pathsUTF16 []uint16
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		pathsUTF16 = append(pathsUTF16, utf16.Encode([]rune(f.Path))...)
		pathsUTF16 = append(pathsUTF16, 0)
	}
	if len(pathsUTF16) == 0 {
		return nil
	}
	pathsUTF16 = append(pathsUTF16, 0) // double null terminator

	// DROPFILES header is 20 bytes: pFiles(4), pt.x(4), pt.y(4), fNC(4), fWide(4)
	const dropFilesHeaderSize = 20
	out := make([]byte, dropFilesHeaderSize+len(pathsUTF16)*2)
	binary.LittleEndian.PutUint32(out[0:4], dropFilesHeaderSize)
	binary.LittleEndian.PutUint32(out[16:20], 1) // fWide = TRUE
	for i, v := range pathsUTF16 {
		binary.LittleEndian.PutUint16(out[dropFilesHeaderSize+i*2:], v)
	}
	return out
}

func decodeUTF16ZBytes(raw []byte) string {
	u16 := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		v := binary.LittleEndian.Uint16(raw[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func trimNullBytes(raw []byte) string {
	if idx := bytes.IndexByte(raw, 0); idx >= 0 {
		raw = raw[:idx]
	}
	return string(raw)
}

func ensureWinPNGBytes(data []byte) ([]byte, error) {
	if len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n" {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeDIBToPNG(dib []byte) ([]byte, error) {
	if len(dib) < 40 {
		return nil, errors.New("DIB header too short")
	}
	headerSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	if headerSize < 40 || headerSize > len(dib) {
		return nil, errors.New("invalid DIB header size")
	}
	width := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	bpp := int(binary.LittleEndian.Uint16(dib[14:16]))
	compression := binary.LittleEndian.Uint32(dib[16:20])
	clrUsed := int(binary.LittleEndian.Uint32(dib[32:36]))

	if width <= 0 || rawHeight == 0 {
		return nil, errors.New("invalid DIB dimensions")
	}
	topDown := rawHeight < 0
	height := rawHeight
	if height < 0 {
		height = -height
	}

	offset := headerSize
	if compression == 3 && headerSize == 40 {
		// BI_BITFIELDS has 3 DWORD masks after BITMAPINFOHEADER
		offset += 12
	}
	var palette []color.NRGBA
	if bpp <= 8 {
		numColors := clrUsed
		if numColors == 0 {
			numColors = 1 << bpp
		}
		if offset+numColors*4 > len(dib) {
			return nil, errors.New("truncated DIB palette")
		}
		palette = make([]color.NRGBA, numColors)
		for i := 0; i < numColors; i++ {
			b := dib[offset+i*4]
			g := dib[offset+i*4+1]
			r := dib[offset+i*4+2]
			palette[i] = color.NRGBA{R: r, G: g, B: b, A: 255}
		}
		offset += numColors * 4
	}

	stride := ((width*bpp + 31) / 32) * 4
	if offset+stride*height > len(dib) {
		return nil, errors.New("truncated DIB pixel data")
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcY := height - 1 - y
		if topDown {
			srcY = y
		}
		row := dib[offset+srcY*stride : offset+(srcY+1)*stride]
		for x := 0; x < width; x++ {
			var c color.NRGBA
			switch bpp {
			case 32:
				b, g, r, a := row[x*4], row[x*4+1], row[x*4+2], row[x*4+3]
				if a == 0 {
					a = 255
				}
				c = color.NRGBA{R: r, G: g, B: b, A: a}
			case 24:
				b, g, r := row[x*3], row[x*3+1], row[x*3+2]
				c = color.NRGBA{R: r, G: g, B: b, A: 255}
			case 8:
				idx := int(row[x])
				if idx < len(palette) {
					c = palette[idx]
				}
			default:
				return nil, fmt.Errorf("unsupported DIB bpp=%d", bpp)
			}
			img.SetNRGBA(x, y, c)
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func encodePNGToDIB(pngBytes []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("empty image")
	}

	const headerSize = 40
	pixelSize := w * h * 4
	dib := make([]byte, headerSize+pixelSize)

	binary.LittleEndian.PutUint32(dib[0:4], headerSize)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(h)) // bottom-up
	binary.LittleEndian.PutUint16(dib[12:14], 1)        // planes
	binary.LittleEndian.PutUint16(dib[14:16], 32)       // 32 bpp BGRA
	binary.LittleEndian.PutUint32(dib[20:24], uint32(pixelSize))

	for y := 0; y < h; y++ {
		dstRow := (h - 1 - y) * w * 4
		for x := 0; x < w; x++ {
			r, g, b, a := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			off := headerSize + dstRow + x*4
			dib[off] = byte(b >> 8)
			dib[off+1] = byte(g >> 8)
			dib[off+2] = byte(r >> 8)
			dib[off+3] = byte(a >> 8)
		}
	}
	return dib, nil
}
