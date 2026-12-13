//go:build linux

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
)

type linuxClipBackend int

const (
	linuxBackendNone linuxClipBackend = iota
	linuxBackendWayland
	linuxBackendXClip
	linuxBackendXSel
)

// LinuxClipboardProvider implements ClipboardProvider using wl-paste/wl-copy on Wayland
// or xclip/xsel on X11, plus active window detection via hyprctl/swaymsg/xdotool/xprop.
type LinuxClipboardProvider struct {
	mu        sync.Mutex
	lastHash  uint64
	token     int64
	initToken bool
}

// NewLinuxClipboardProvider creates a Linux clipboard provider.
func NewLinuxClipboardProvider() *LinuxClipboardProvider {
	return &LinuxClipboardProvider{}
}

func detectLinuxClipBackend() linuxClipBackend {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			if _, err := exec.LookPath("wl-copy"); err == nil {
				return linuxBackendWayland
			}
		}
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		return linuxBackendXClip
	}
	if _, err := exec.LookPath("xsel"); err == nil {
		return linuxBackendXSel
	}
	return linuxBackendNone
}

func (p *LinuxClipboardProvider) ReadAll(ctx context.Context) (*ClipboardPayload, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	backend := detectLinuxClipBackend()
	if backend == linuxBackendNone {
		return nil, errors.New("no Linux clipboard tool found (install wl-clipboard for Wayland or xclip/xsel for X11)")
	}

	payload := &ClipboardPayload{}
	targets := p.listTargets(ctx, backend)

	// Text
	if hasAnyTarget(targets, "text/plain;charset=utf-8", "text/plain", "UTF8_STRING", "STRING", "TEXT") || len(targets) == 0 {
		if raw, err := p.readTarget(ctx, backend, ""); err == nil && len(raw) > 0 {
			payload.Text = string(raw)
			payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeText)
		}
	}

	// HTML
	if hasAnyTarget(targets, "text/html") {
		if raw, err := p.readTarget(ctx, backend, "text/html"); err == nil && len(raw) > 0 {
			payload.HTML = string(raw)
			payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeHTML)
		}
	}

	// RTF
	for _, rtfMime := range []string{"text/rtf", "application/rtf"} {
		if hasAnyTarget(targets, rtfMime) {
			if raw, err := p.readTarget(ctx, backend, rtfMime); err == nil && len(raw) > 0 {
				payload.RTF = string(raw)
				payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeRTF)
				break
			}
		}
	}

	// Image (PNG)
	if hasAnyTarget(targets, "image/png") {
		if raw, err := p.readTarget(ctx, backend, "image/png"); err == nil && len(raw) > 0 {
			payload.Image = raw
			payload.ImageFormat = "png"
			payload.Types = appendUniqueContentType(payload.Types, domain.ContentTypeImage)
		}
	}

	// Files (text/uri-list)
	if hasAnyTarget(targets, "text/uri-list") {
		if raw, err := p.readTarget(ctx, backend, "text/uri-list"); err == nil && len(raw) > 0 {
			for _, fp := range ParseURIList(string(raw)) {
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

func (p *LinuxClipboardProvider) Write(ctx context.Context, payload *ClipboardPayload) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if payload == nil {
		return p.Clear(ctx)
	}

	backend := detectLinuxClipBackend()
	if backend == linuxBackendNone {
		return errors.New("no Linux clipboard tool found (install wl-clipboard for Wayland or xclip/xsel for X11)")
	}

	// Select primary representation for Linux clipboard tools (which own one target per copy process).
	switch {
	case len(payload.Files) > 0:
		paths := make([]string, 0, len(payload.Files))
		for _, f := range payload.Files {
			if f.Path != "" {
				paths = append(paths, f.Path)
			}
		}
		uriList := FormatURIList(paths)
		if uriList != "" {
			return p.writeTarget(ctx, backend, "text/uri-list", []byte(uriList))
		}
	case len(payload.Image) > 0:
		return p.writeTarget(ctx, backend, "image/png", payload.Image)
	case payload.HTML != "" && payload.Text == "":
		return p.writeTarget(ctx, backend, "text/html", []byte(payload.HTML))
	case payload.RTF != "" && payload.Text == "":
		return p.writeTarget(ctx, backend, "text/rtf", []byte(payload.RTF))
	case payload.Text != "":
		return p.writeTarget(ctx, backend, "text/plain;charset=utf-8", []byte(payload.Text))
	}

	return p.Clear(ctx)
}

func (p *LinuxClipboardProvider) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	backend := detectLinuxClipBackend()
	switch backend {
	case linuxBackendWayland:
		return exec.CommandContext(ctx, "wl-copy", "--clear").Run()
	case linuxBackendXClip:
		cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-i")
		cmd.Stdin = bytes.NewReader(nil)
		cmd.Stdout = nil
		cmd.Stderr = nil
		return cmd.Run()
	case linuxBackendXSel:
		return exec.CommandContext(ctx, "xsel", "--clipboard", "--clear").Run()
	default:
		return errors.New("no Linux clipboard tool found")
	}
}

func (p *LinuxClipboardProvider) ChangeToken(ctx context.Context) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	backend := detectLinuxClipBackend()
	if backend == linuxBackendNone {
		return 0, errors.New("no Linux clipboard tool found")
	}

	h := p.computeClipboardHash(ctx, backend)

	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.initToken {
		p.initToken = true
		p.lastHash = h
		p.token = 1
	} else if h != p.lastHash {
		p.lastHash = h
		p.token++
	}
	return p.token, nil
}

func (p *LinuxClipboardProvider) Watch(ctx context.Context, interval time.Duration) (<-chan ClipboardEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if interval <= 0 {
		interval = 350 * time.Millisecond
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

func (p *LinuxClipboardProvider) ActiveApp(ctx context.Context) (*ActiveAppInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Wayland compositors first if WAYLAND_DISPLAY is set.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if info := activeAppHyprland(ctx); info != nil {
			return info, nil
		}
		if info := activeAppSway(ctx); info != nil {
			return info, nil
		}
	}

	// X11 fallback via xdotool or xprop.
	if info := activeAppXdotool(ctx); info != nil {
		return info, nil
	}
	if info := activeAppXprop(ctx); info != nil {
		return info, nil
	}

	return &ActiveAppInfo{}, nil
}

func (p *LinuxClipboardProvider) listTargets(ctx context.Context, backend linuxClipBackend) []string {
	var out []byte
	var err error
	switch backend {
	case linuxBackendWayland:
		out, err = exec.CommandContext(ctx, "wl-paste", "--list-types").Output()
	case linuxBackendXClip:
		out, err = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "TARGETS", "-o").Output()
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	var targets []string
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		if t != "" {
			targets = append(targets, t)
		}
	}
	return targets
}

func (p *LinuxClipboardProvider) readTarget(ctx context.Context, backend linuxClipBackend, mimeType string) ([]byte, error) {
	switch backend {
	case linuxBackendWayland:
		args := []string{"--no-newline"}
		if mimeType != "" {
			args = append(args, "--type", mimeType)
		}
		return exec.CommandContext(ctx, "wl-paste", args...).Output()
	case linuxBackendXClip:
		args := []string{"-selection", "clipboard", "-o"}
		if mimeType != "" {
			args = []string{"-selection", "clipboard", "-t", mimeType, "-o"}
		}
		return exec.CommandContext(ctx, "xclip", args...).Output()
	case linuxBackendXSel:
		if mimeType != "" && !strings.HasPrefix(mimeType, "text/plain") {
			return nil, errors.New("xsel only supports plain text")
		}
		return exec.CommandContext(ctx, "xsel", "--clipboard", "--output").Output()
	default:
		return nil, errors.New("unsupported clipboard backend")
	}
}

func (p *LinuxClipboardProvider) writeTarget(ctx context.Context, backend linuxClipBackend, mimeType string, data []byte) error {
	switch backend {
	case linuxBackendWayland:
		args := []string{}
		if mimeType != "" {
			args = append(args, "--type", mimeType)
		}
		cmd := exec.CommandContext(ctx, "wl-copy", args...)
		cmd.Stdin = bytes.NewReader(data)
		cmd.Stdout = nil
		cmd.Stderr = nil
		return cmd.Run()
	case linuxBackendXClip:
		args := []string{"-selection", "clipboard", "-i"}
		if mimeType != "" {
			args = []string{"-selection", "clipboard", "-t", mimeType, "-i"}
		}
		cmd := exec.CommandContext(ctx, "xclip", args...)
		cmd.Stdin = bytes.NewReader(data)
		cmd.Stdout = nil
		cmd.Stderr = nil
		return cmd.Run()
	case linuxBackendXSel:
		cmd := exec.CommandContext(ctx, "xsel", "--clipboard", "--input")
		cmd.Stdin = bytes.NewReader(data)
		cmd.Stdout = nil
		cmd.Stderr = nil
		return cmd.Run()
	default:
		return errors.New("unsupported clipboard backend")
	}
}

func (p *LinuxClipboardProvider) computeClipboardHash(ctx context.Context, backend linuxClipBackend) uint64 {
	hasher := fnv.New64a()
	targets := p.listTargets(ctx, backend)
	for _, t := range targets {
		_, _ = hasher.Write([]byte(t))
		_, _ = hasher.Write([]byte{0})
	}

	// Hash the highest-priority content representation(s).
	if raw, err := p.readTarget(ctx, backend, ""); err == nil && len(raw) > 0 {
		_, _ = hasher.Write([]byte("T:"))
		_, _ = hasher.Write(raw)
	}
	if hasAnyTarget(targets, "image/png") {
		if raw, err := p.readTarget(ctx, backend, "image/png"); err == nil && len(raw) > 0 {
			_, _ = hasher.Write([]byte("I:"))
			_, _ = hasher.Write(raw)
		}
	}
	if hasAnyTarget(targets, "text/uri-list") {
		if raw, err := p.readTarget(ctx, backend, "text/uri-list"); err == nil && len(raw) > 0 {
			_, _ = hasher.Write([]byte("F:"))
			_, _ = hasher.Write(raw)
		}
	}
	return hasher.Sum64()
}

func hasAnyTarget(targets []string, candidates ...string) bool {
	for _, t := range targets {
		for _, c := range candidates {
			if strings.EqualFold(t, c) {
				return true
			}
		}
	}
	return false
}

func activeAppHyprland(ctx context.Context) *ActiveAppInfo {
	if _, err := exec.LookPath("hyprctl"); err != nil {
		return nil
	}
	out, err := exec.CommandContext(ctx, "hyprctl", "activewindow", "-j").Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	var win struct {
		Address string `json:"address"`
		Class   string `json:"class"`
		Title   string `json:"title"`
		PID     int    `json:"pid"`
	}
	if err := json.Unmarshal(out, &win); err != nil || (win.Class == "" && win.Title == "" && win.PID == 0) {
		return nil
	}
	return &ActiveAppInfo{
		Identifier:  win.Class,
		Name:        win.Class,
		WindowTitle: win.Title,
		PID:         win.PID,
		Handle:      parseWindowID(win.Address),
	}
}

func activeAppSway(ctx context.Context) *ActiveAppInfo {
	if _, err := exec.LookPath("swaymsg"); err != nil {
		return nil
	}
	out, err := exec.CommandContext(ctx, "swaymsg", "-t", "get_tree").Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	type swayNode struct {
		ID      uint64     `json:"id"`
		Focused bool       `json:"focused"`
		Name    string     `json:"name"`
		AppID   string     `json:"app_id"`
		PID     int        `json:"pid"`
		Nodes   []swayNode `json:"nodes"`
		Float   []swayNode `json:"floating_nodes"`
	}
	var root swayNode
	if err := json.Unmarshal(out, &root); err != nil {
		return nil
	}
	var findFocused func(n *swayNode) *swayNode
	findFocused = func(n *swayNode) *swayNode {
		if n.Focused {
			return n
		}
		for i := range n.Nodes {
			if f := findFocused(&n.Nodes[i]); f != nil {
				return f
			}
		}
		for i := range n.Float {
			if f := findFocused(&n.Float[i]); f != nil {
				return f
			}
		}
		return nil
	}
	if f := findFocused(&root); f != nil {
		name := f.AppID
		if name == "" && f.PID > 0 {
			name = procCommName(f.PID)
		}
		return &ActiveAppInfo{
			Identifier:  name,
			Name:        name,
			WindowTitle: f.Name,
			PID:         f.PID,
			Handle:      f.ID,
		}
	}
	return nil
}

func activeAppXdotool(ctx context.Context) *ActiveAppInfo {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return nil
	}
	winOut, err := exec.CommandContext(ctx, "xdotool", "getactivewindow").Output()
	if err != nil {
		return nil
	}
	winID := strings.TrimSpace(string(winOut))
	if winID == "" {
		return nil
	}

	info := &ActiveAppInfo{Handle: parseWindowID(winID)}
	if pidOut, err := exec.CommandContext(ctx, "xdotool", "getwindowpid", winID).Output(); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(pidOut))); err == nil {
			info.PID = pid
			comm := procCommName(pid)
			info.Identifier = comm
			info.Name = comm
		}
	}
	if nameOut, err := exec.CommandContext(ctx, "xdotool", "getwindowname", winID).Output(); err == nil {
		info.WindowTitle = strings.TrimSpace(string(nameOut))
	}
	return info
}

func activeAppXprop(ctx context.Context) *ActiveAppInfo {
	if _, err := exec.LookPath("xprop"); err != nil {
		return nil
	}
	rootOut, err := exec.CommandContext(ctx, "xprop", "-root", "_NET_ACTIVE_WINDOW").Output()
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(rootOut))
	if len(fields) == 0 {
		return nil
	}
	winID := fields[len(fields)-1]
	if winID == "" || winID == "0x0" {
		return nil
	}

	propOut, err := exec.CommandContext(ctx, "xprop", "-id", winID, "_NET_WM_NAME", "WM_NAME", "_NET_WM_PID", "WM_CLASS").Output()
	if err != nil {
		return nil
	}
	info := &ActiveAppInfo{Handle: parseWindowID(winID)}
	for _, line := range strings.Split(string(propOut), "\n") {
		switch {
		case strings.HasPrefix(line, "_NET_WM_PID("):
			if idx := strings.Index(line, "="); idx >= 0 {
				if pid, err := strconv.Atoi(strings.TrimSpace(line[idx+1:])); err == nil {
					info.PID = pid
				}
			}
		case strings.HasPrefix(line, "_NET_WM_NAME("), strings.HasPrefix(line, "WM_NAME("):
			if info.WindowTitle == "" {
				if idx := strings.Index(line, "="); idx >= 0 {
					info.WindowTitle = strings.Trim(strings.TrimSpace(line[idx+1:]), `"`)
				}
			}
		case strings.HasPrefix(line, "WM_CLASS("):
			if idx := strings.Index(line, "="); idx >= 0 {
				parts := strings.Split(line[idx+1:], ",")
				last := strings.Trim(strings.TrimSpace(parts[len(parts)-1]), `"`)
				if last != "" {
					info.Identifier = last
					info.Name = last
				}
			}
		}
	}
	if info.Name == "" && info.PID > 0 {
		comm := procCommName(info.PID)
		info.Identifier = comm
		info.Name = comm
	}
	return info
}

func procCommName(pid int) string {
	if pid <= 0 {
		return ""
	}
	if raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
		return strings.TrimSpace(string(raw))
	}
	if exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil {
		return filepath.Base(exe)
	}
	return ""
}
