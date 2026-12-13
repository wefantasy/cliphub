//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation

#include <ApplicationServices/ApplicationServices.h>
#include <stdint.h>

static int cliphubIsInputBusy(int targetKeyCode) {
	CGEventFlags flags = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
	CGEventFlags mask = kCGEventFlagMaskCommand
	                  | kCGEventFlagMaskAlternate
	                  | kCGEventFlagMaskShift
	                  | kCGEventFlagMaskControl;
	if ((flags & mask) != 0) {
		return 1;
	}
	if (targetKeyCode >= 0 && CGEventSourceKeyState(kCGEventSourceStateHIDSystemState, (CGKeyCode)targetKeyCode)) {
		return 1;
	}
	return 0;
}

static int cliphubPostKey(CGKeyCode keyCode, CGEventFlags flags) {
	CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStatePrivate);
	CGEventRef keyDown = CGEventCreateKeyboardEvent(source, keyCode, true);
	CGEventRef keyUp = CGEventCreateKeyboardEvent(source, keyCode, false);
	if (keyDown == NULL || keyUp == NULL) {
		if (keyDown != NULL) CFRelease(keyDown);
		if (keyUp != NULL) CFRelease(keyUp);
		if (source != NULL) CFRelease(source);
		return 0;
	}
	CGEventSetFlags(keyDown, flags);
	CGEventSetFlags(keyUp, flags);
	CGEventPost(kCGHIDEventTap, keyDown);
	CGEventPost(kCGHIDEventTap, keyUp);
	CFRelease(keyDown);
	CFRelease(keyUp);
	if (source != NULL) CFRelease(source);
	return 1;
}

static int cliphubPostUnicodeChunk(const UniChar *chars, UniCharCount count) {
	if (chars == NULL || count == 0) {
		return 1;
	}
	CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStatePrivate);
	CGEventRef keyDown = CGEventCreateKeyboardEvent(source, 0, true);
	CGEventRef keyUp = CGEventCreateKeyboardEvent(source, 0, false);
	if (keyDown == NULL || keyUp == NULL) {
		if (keyDown != NULL) CFRelease(keyDown);
		if (keyUp != NULL) CFRelease(keyUp);
		if (source != NULL) CFRelease(source);
		return 0;
	}
	CGEventKeyboardSetUnicodeString(keyDown, count, chars);
	CGEventKeyboardSetUnicodeString(keyUp, count, chars);
	CGEventPost(kCGHIDEventTap, keyDown);
	CGEventPost(kCGHIDEventTap, keyUp);
	CFRelease(keyDown);
	CFRelease(keyUp);
	if (source != NULL) CFRelease(source);
	return 1;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"
)

// DarwinInputProvider implements InputProvider using CoreGraphics CGEvent APIs.
type DarwinInputProvider struct {
	clip ClipboardProvider
}

// NewDarwinInputProvider creates a macOS synthetic input provider.
func NewDarwinInputProvider(clip ClipboardProvider) *DarwinInputProvider {
	return &DarwinInputProvider{clip: clip}
}

func waitDarwinInputIdle(ctx context.Context, targetKeyCode int) error {
	return waitForModifiersRelease(
		ctx,
		func() bool { return C.cliphubIsInputBusy(C.int(targetKeyCode)) != 0 },
		defaultModifierReleaseTimeout,
		defaultModifierPollInterval,
		defaultModifierSettleDelay,
	)
}

func (p *DarwinInputProvider) SimulatePaste(ctx context.Context) error {
	if err := waitDarwinInputIdle(ctx, 9); err != nil {
		return err
	}
	// Keycode 9 is 'V' on macOS US layout.
	if ok := C.cliphubPostKey(C.CGKeyCode(9), C.kCGEventFlagMaskCommand); ok == 0 {
		return errors.New("failed to post Cmd+V CGEvent")
	}
	return nil
}

func (p *DarwinInputProvider) SimulateKeys(ctx context.Context, sequence string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sequence == "" {
		return nil
	}

	if spec, err := ParseHotkey(sequence); err == nil {
		if spec.Modifiers != 0 || IsSpecialKey(spec.Key) {
			code, ok := darwinKeyCode(spec.Key)
			if !ok {
				return fmt.Errorf("unsupported macOS key %q", spec.Key)
			}
			flags := darwinCGFlags(spec.Modifiers)
			if err := waitDarwinInputIdle(ctx, int(code)); err != nil {
				return err
			}
			if ok := C.cliphubPostKey(C.CGKeyCode(code), flags); ok == 0 {
				return fmt.Errorf("failed to post CGEvent for %q", sequence)
			}
			return nil
		}
	}

	if err := waitDarwinInputIdle(ctx, -1); err != nil {
		return err
	}
	return p.typeUnicode(ctx, sequence)
}

func (p *DarwinInputProvider) typeUnicode(ctx context.Context, text string) error {
	units := utf16.Encode([]rune(text))
	const maxChunk = 20
	for i := 0; i < len(units); i += maxChunk {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := i + maxChunk
		if end > len(units) {
			end = len(units)
		}
		chunk := units[i:end]
		if ok := C.cliphubPostUnicodeChunk((*C.UniChar)(unsafe.Pointer(&chunk[0])), C.UniCharCount(len(chunk))); ok == 0 {
			return errors.New("failed to post unicode CGEvent")
		}
	}
	return nil
}

func (p *DarwinInputProvider) CaptureSelection(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.clip == nil {
		return "", errors.New("clipboard provider is not configured")
	}
	if err := waitDarwinInputIdle(ctx, 8); err != nil {
		return "", err
	}

	beforeToken, err := p.clip.ChangeToken(ctx)
	if err != nil {
		return "", err
	}
	saved, _ := p.clip.ReadAll(ctx)

	// Restore the user's prior clipboard on exit even if selection capture timed out.
	defer func() {
		restoreCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if saved != nil && len(saved.Types) > 0 {
			_ = p.clip.Write(restoreCtx, saved)
		} else {
			_ = p.clip.Clear(restoreCtx)
		}
	}()

	// Keycode 8 is 'C' on macOS.
	if ok := C.cliphubPostKey(C.CGKeyCode(8), C.kCGEventFlagMaskCommand); ok == 0 {
		return "", errors.New("failed to post Cmd+C CGEvent")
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

func darwinCGFlags(mods ModifierMask) C.CGEventFlags {
	var flags C.CGEventFlags
	if mods&ModSuper != 0 {
		flags |= C.kCGEventFlagMaskCommand
	}
	if mods&ModAlt != 0 {
		flags |= C.kCGEventFlagMaskAlternate
	}
	if mods&ModShift != 0 {
		flags |= C.kCGEventFlagMaskShift
	}
	if mods&ModCtrl != 0 {
		flags |= C.kCGEventFlagMaskControl
	}
	return flags
}
