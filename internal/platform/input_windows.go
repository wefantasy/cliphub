//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	winInputKeyboard    = 1
	winKeyEventKeyUp    = 0x0002
	winKeyEventUnicode  = 0x0004
	vkControl           = 0x11
	vkMenu              = 0x12
	vkShift             = 0x10
	vkLWin              = 0x5B
	vkRWin              = 0x5C
)

var (
	procSendInput        = user32DLL.NewProc("SendInput")
	procGetAsyncKeyState = user32DLL.NewProc("GetAsyncKeyState")
)

type winKeybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInput struct {
	inputType uint32
	_         uint32
	ki        winKeybdInput
	_         [8]byte
}

// WindowsInputProvider implements InputProvider using Win32 SendInput.
type WindowsInputProvider struct {
	clip ClipboardProvider
}

// NewWindowsInputProvider creates a Windows synthetic input provider.
func NewWindowsInputProvider(clip ClipboardProvider) *WindowsInputProvider {
	return &WindowsInputProvider{clip: clip}
}

func winKeyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return (uint16(r) & 0x8000) != 0
}

func waitWindowsInputIdle(ctx context.Context, targetVK uint16) error {
	return waitForModifiersRelease(
		ctx,
		func() bool {
			if winKeyDown(vkControl) || winKeyDown(vkMenu) || winKeyDown(vkShift) || winKeyDown(vkLWin) || winKeyDown(vkRWin) {
				return true
			}
			return targetVK != 0 && winKeyDown(targetVK)
		},
		defaultModifierReleaseTimeout,
		defaultModifierPollInterval,
		defaultModifierSettleDelay,
	)
}

func (p *WindowsInputProvider) SimulatePaste(ctx context.Context) error {
	if err := waitWindowsInputIdle(ctx, 'V'); err != nil {
		return err
	}
	return sendWinChord(ModCtrl, 'V')
}

func (p *WindowsInputProvider) SimulateKeys(ctx context.Context, sequence string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sequence == "" {
		return nil
	}

	if spec, err := ParseHotkey(sequence); err == nil {
		if spec.Modifiers != 0 || IsSpecialKey(spec.Key) {
			vk, ok := windowsVirtualKey(spec.Key)
			if !ok {
				return fmt.Errorf("unsupported Windows key %q", spec.Key)
			}
			if err := waitWindowsInputIdle(ctx, uint16(vk)); err != nil {
				return err
			}
			return sendWinChord(spec.Modifiers, uint16(vk))
		}
	}

	if err := waitWindowsInputIdle(ctx, 0); err != nil {
		return err
	}
	return sendWinUnicodeString(ctx, sequence)
}

func (p *WindowsInputProvider) CaptureSelection(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.clip == nil {
		return "", errors.New("clipboard provider is not configured")
	}
	if err := waitWindowsInputIdle(ctx, 'C'); err != nil {
		return "", err
	}

	beforeToken, err := p.clip.ChangeToken(ctx)
	if err != nil {
		return "", err
	}
	saved, _ := p.clip.ReadAll(ctx)

	defer func() {
		restoreCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if saved != nil && len(saved.Types) > 0 {
			_ = p.clip.Write(restoreCtx, saved)
		} else {
			_ = p.clip.Clear(restoreCtx)
		}
	}()

	if err := sendWinChord(ModCtrl, 'C'); err != nil {
		return "", err
	}

	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		tok, err := p.clip.ChangeToken(ctx)
		if err == nil && tok != beforeToken {
			payload, readErr := p.clip.ReadAll(ctx)
			if readErr != nil {
				return "", readErr
			}
			return payload.Text, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(15 * time.Millisecond):
		}
	}

	return "", errors.New("timed out waiting for selection copy")
}

func sendWinChord(mods ModifierMask, vk uint16) error {
	var inputs []winInput
	modVKs := windowsModVKs(mods)

	for _, m := range modVKs {
		inputs = append(inputs, winInput{
			inputType: winInputKeyboard,
			ki:        winKeybdInput{wVk: m},
		})
	}
	inputs = append(inputs,
		winInput{inputType: winInputKeyboard, ki: winKeybdInput{wVk: vk}},
		winInput{inputType: winInputKeyboard, ki: winKeybdInput{wVk: vk, dwFlags: winKeyEventKeyUp}},
	)
	for i := len(modVKs) - 1; i >= 0; i-- {
		inputs = append(inputs, winInput{
			inputType: winInputKeyboard,
			ki:        winKeybdInput{wVk: modVKs[i], dwFlags: winKeyEventKeyUp},
		})
	}

	return dispatchWinInputs(inputs)
}

func sendWinUnicodeString(ctx context.Context, text string) error {
	units := utf16.Encode([]rune(text))
	if len(units) == 0 {
		return nil
	}
	inputs := make([]winInput, 0, len(units)*2)
	for _, u := range units {
		if err := ctx.Err(); err != nil {
			return err
		}
		inputs = append(inputs,
			winInput{
				inputType: winInputKeyboard,
				ki: winKeybdInput{
					wScan:   u,
					dwFlags: winKeyEventUnicode,
				},
			},
			winInput{
				inputType: winInputKeyboard,
				ki: winKeybdInput{
					wScan:   u,
					dwFlags: winKeyEventUnicode | winKeyEventKeyUp,
				},
			},
		)
	}
	return dispatchWinInputs(inputs)
}

func dispatchWinInputs(inputs []winInput) error {
	if len(inputs) == 0 {
		return nil
	}
	sent, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if int(sent) != len(inputs) {
		return fmt.Errorf("SendInput sent %d/%d events: %w", sent, len(inputs), err)
	}
	return nil
}

func windowsModVKs(mods ModifierMask) []uint16 {
	var out []uint16
	if mods&ModCtrl != 0 {
		out = append(out, vkControl)
	}
	if mods&ModAlt != 0 {
		out = append(out, vkMenu)
	}
	if mods&ModShift != 0 {
		out = append(out, vkShift)
	}
	if mods&ModSuper != 0 {
		out = append(out, vkLWin)
	}
	return out
}
