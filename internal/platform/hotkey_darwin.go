//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Carbon

#include <Carbon/Carbon.h>
#include <stdint.h>

extern void cliphubOnDarwinHotkey(uint32_t hotkeyID);

static OSStatus cliphubCarbonHotkeyHandler(EventHandlerCallRef nextHandler, EventRef theEvent, void *userData) {
	EventHotKeyID hkID;
	OSStatus status = GetEventParameter(
		theEvent,
		kEventParamDirectObject,
		typeEventHotKeyID,
		NULL,
		sizeof(hkID),
		NULL,
		&hkID
	);
	if (status == noErr) {
		cliphubOnDarwinHotkey((uint32_t)hkID.id);
	}
	return noErr;
}

static OSStatus cliphubInstallHotkeyHandler(void) {
	EventTypeSpec eventType;
	eventType.eventClass = kEventClassKeyboard;
	eventType.eventKind = kEventHotKeyPressed;
	return InstallApplicationEventHandler(
		NewEventHandlerUPP(cliphubCarbonHotkeyHandler),
		1,
		&eventType,
		NULL,
		NULL
	);
}

static OSStatus cliphubRegisterCarbonHotkey(uint32_t keyCode, uint32_t modifiers, uint32_t id, EventHotKeyRef *outRef) {
	EventHotKeyID hkID;
	hkID.signature = 'CHUB';
	hkID.id = id;
	return RegisterEventHotKey(keyCode, modifiers, hkID, GetApplicationEventTarget(), 0, outRef);
}

static OSStatus cliphubUnregisterCarbonHotkey(EventHotKeyRef ref) {
	return UnregisterEventHotKey(ref);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
)

type darwinHotkeyEntry struct {
	id       string
	numID    uint32
	combo    string
	ref      C.EventHotKeyRef
	callback HotkeyCallback
}

var (
	darwinHotkeyMu      sync.RWMutex
	darwinHotkeysByNum  = make(map[uint32]*darwinHotkeyEntry)
	darwinHandlerOnce   sync.Once
	darwinHandlerStatus C.OSStatus
)

//export cliphubOnDarwinHotkey
func cliphubOnDarwinHotkey(hotkeyID C.uint32_t) {
	darwinHotkeyMu.RLock()
	entry, ok := darwinHotkeysByNum[uint32(hotkeyID)]
	var cb HotkeyCallback
	var id, combo string
	if ok && entry != nil {
		cb = entry.callback
		id = entry.id
		combo = entry.combo
	}
	darwinHotkeyMu.RUnlock()

	if cb != nil {
		go cb(id, combo)
	}
}

// DarwinHotkeyProvider implements HotkeyProvider using Carbon RegisterEventHotKey.
type DarwinHotkeyProvider struct {
	mu       sync.Mutex
	nextID   uint32
	entries  map[string]*darwinHotkeyEntry
}

// NewDarwinHotkeyProvider creates a macOS global hotkey provider.
func NewDarwinHotkeyProvider() *DarwinHotkeyProvider {
	return &DarwinHotkeyProvider{
		nextID:  1,
		entries: make(map[string]*darwinHotkeyEntry),
	}
}

func (p *DarwinHotkeyProvider) Register(id string, combo string, callback HotkeyCallback) error {
	if id == "" {
		return errors.New("hotkey id cannot be empty")
	}
	if callback == nil {
		return errors.New("hotkey callback cannot be nil")
	}

	spec, err := ParseHotkey(combo)
	if err != nil {
		return err
	}

	keyCode, ok := darwinKeyCode(spec.Key)
	if !ok {
		return fmt.Errorf("unsupported macOS key %q", spec.Key)
	}
	mods := darwinCarbonModifiers(spec.Modifiers)

	darwinHandlerOnce.Do(func() {
		darwinHandlerStatus = C.cliphubInstallHotkeyHandler()
	})
	if darwinHandlerStatus != C.noErr {
		return fmt.Errorf("failed to install Carbon hotkey handler (OSStatus=%d)", int(darwinHandlerStatus))
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if existing, exists := p.entries[id]; exists {
		p.unregisterLocked(existing)
	}

	numID := p.nextID
	p.nextID++

	var ref C.EventHotKeyRef
	status := C.cliphubRegisterCarbonHotkey(C.uint32_t(keyCode), C.uint32_t(mods), C.uint32_t(numID), &ref)
	if status != C.noErr {
		return fmt.Errorf("RegisterEventHotKey(%q) failed (OSStatus=%d)", spec.Normalized, int(status))
	}

	entry := &darwinHotkeyEntry{
		id:       id,
		numID:    numID,
		combo:    spec.Normalized,
		ref:      ref,
		callback: callback,
	}
	p.entries[id] = entry

	darwinHotkeyMu.Lock()
	darwinHotkeysByNum[numID] = entry
	darwinHotkeyMu.Unlock()

	return nil
}

func (p *DarwinHotkeyProvider) Unregister(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	entry, exists := p.entries[id]
	if !exists {
		return nil
	}
	return p.unregisterLocked(entry)
}

func (p *DarwinHotkeyProvider) UnregisterAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	var firstErr error
	for _, entry := range p.entries {
		if err := p.unregisterLocked(entry); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (p *DarwinHotkeyProvider) unregisterLocked(entry *darwinHotkeyEntry) error {
	delete(p.entries, entry.id)

	darwinHotkeyMu.Lock()
	delete(darwinHotkeysByNum, entry.numID)
	darwinHotkeyMu.Unlock()

	if entry.ref != nil {
		status := C.cliphubUnregisterCarbonHotkey(entry.ref)
		entry.ref = nil
		if status != C.noErr {
			return fmt.Errorf("UnregisterEventHotKey(%q) failed (OSStatus=%d)", entry.id, int(status))
		}
	}
	return nil
}

func darwinCarbonModifiers(mods ModifierMask) uint32 {
	var out uint32
	if mods&ModSuper != 0 {
		out |= uint32(C.cmdKey)
	}
	if mods&ModAlt != 0 {
		out |= uint32(C.optionKey)
	}
	if mods&ModShift != 0 {
		out |= uint32(C.shiftKey)
	}
	if mods&ModCtrl != 0 {
		out |= uint32(C.controlKey)
	}
	return out
}

var darwinKeyCodeTable = map[string]uint32{
	"A":           0x00,
	"S":           0x01,
	"D":           0x02,
	"F":           0x03,
	"H":           0x04,
	"G":           0x05,
	"Z":           0x06,
	"X":           0x07,
	"C":           0x08,
	"V":           0x09,
	"B":           0x0B,
	"Q":           0x0C,
	"W":           0x0D,
	"E":           0x0E,
	"R":           0x0F,
	"Y":           0x10,
	"T":           0x11,
	"1":           0x12,
	"2":           0x13,
	"3":           0x14,
	"4":           0x15,
	"6":           0x16,
	"5":           0x17,
	"=":           0x18,
	"9":           0x19,
	"7":           0x1A,
	"-":           0x1B,
	"8":           0x1C,
	"0":           0x1D,
	"]":           0x1E,
	"O":           0x1F,
	"U":           0x20,
	"[":           0x21,
	"I":           0x22,
	"P":           0x23,
	"Enter":       0x24,
	"L":           0x25,
	"J":           0x26,
	"'":           0x27,
	"K":           0x28,
	";":           0x29,
	`\`:           0x2A,
	",":           0x2B,
	"/":           0x2C,
	"N":           0x2D,
	"M":           0x2E,
	".":           0x2F,
	"Tab":         0x30,
	"Space":       0x31,
	"`":           0x32,
	"Backspace":   0x33,
	"Escape":      0x35,
	"F17":         0x40,
	"F18":         0x4F,
	"F19":         0x50,
	"F20":         0x5A,
	"F5":          0x60,
	"F6":          0x61,
	"F7":          0x62,
	"F3":          0x63,
	"F8":          0x64,
	"F9":          0x65,
	"F11":         0x67,
	"F13":         0x69,
	"F16":         0x6A,
	"F14":         0x6B,
	"F10":         0x6D,
	"F12":         0x6F,
	"F15":         0x71,
	"Insert":      0x72,
	"Home":        0x73,
	"PageUp":      0x74,
	"Delete":      0x75,
	"F4":          0x76,
	"End":         0x77,
	"F2":          0x78,
	"PageDown":    0x79,
	"F1":          0x7A,
	"Left":        0x7B,
	"Right":       0x7C,
	"Down":        0x7D,
	"Up":          0x7E,
	"CapsLock":    0x39,
	"PrintScreen": 0x69,
}

func darwinKeyCode(key string) (uint32, bool) {
	code, ok := darwinKeyCodeTable[key]
	return code, ok
}
