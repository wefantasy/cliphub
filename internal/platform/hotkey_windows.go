//go:build windows

package platform

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"
)

const (
	winModAlt      = 0x0001
	winModCtrl     = 0x0002
	winModShift    = 0x0004
	winModWin      = 0x0008
	winModNoRepeat = 0x4000

	wmHotkey = 0x0312
	wmAppCmd = 0x8001
)

var (
	procGetMessageW       = user32DLL.NewProc("GetMessageW")
	procRegisterHotKey    = user32DLL.NewProc("RegisterHotKey")
	procUnregisterHotKey  = user32DLL.NewProc("UnregisterHotKey")
	procPostThreadMessage = user32DLL.NewProc("PostThreadMessageW")
	procGetCurrentThread  = kernel32DLL.NewProc("GetCurrentThreadId")
)

type winPoint struct {
	x int32
	y int32
}

type winMSG struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       winPoint
	lPrivate uint32
}

type winHotkeyCmdKind int

const (
	winHKCmdRegister winHotkeyCmdKind = iota
	winHKCmdUnregister
	winHKCmdUnregisterAll
)

type winHotkeyCmd struct {
	kind  winHotkeyCmdKind
	numID uint32
	mods  uint32
	vk    uint32
	reply chan error
}

type winHotkeyEntry struct {
	id       string
	numID    uint32
	combo    string
	callback HotkeyCallback
}

// WindowsHotkeyProvider implements HotkeyProvider using a dedicated locked OS thread
// running a Win32 GetMessageW loop with RegisterHotKey / UnregisterHotKey.
type WindowsHotkeyProvider struct {
	startOnce sync.Once
	threadID  uint32

	cmdMu sync.Mutex
	cmds  []winHotkeyCmd

	mu        sync.RWMutex
	nextID    uint32
	byID      map[string]*winHotkeyEntry
	byNumID   map[uint32]*winHotkeyEntry
}

// NewWindowsHotkeyProvider creates a Windows global hotkey provider.
func NewWindowsHotkeyProvider() *WindowsHotkeyProvider {
	return &WindowsHotkeyProvider{
		nextID:  1,
		byID:    make(map[string]*winHotkeyEntry),
		byNumID: make(map[uint32]*winHotkeyEntry),
	}
}

func (p *WindowsHotkeyProvider) ensureLoop() {
	p.startOnce.Do(func() {
		ready := make(chan struct{})
		go p.runMessageLoop(ready)
		<-ready
	})
}

func (p *WindowsHotkeyProvider) runMessageLoop(ready chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	tid, _, _ := procGetCurrentThread.Call()
	p.threadID = uint32(tid)

	// Force message queue creation on this thread before accepting PostThreadMessageW.
	var msg winMSG
	close(ready)

	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}

		switch msg.message {
		case wmAppCmd:
			p.drainCommands()
		case wmHotkey:
			numID := uint32(msg.wParam)
			p.mu.RLock()
			entry := p.byNumID[numID]
			var cb HotkeyCallback
			var id, combo string
			if entry != nil {
				cb = entry.callback
				id = entry.id
				combo = entry.combo
			}
			p.mu.RUnlock()
			if cb != nil {
				go cb(id, combo)
			}
		}
	}
}

func (p *WindowsHotkeyProvider) drainCommands() {
	p.cmdMu.Lock()
	queue := p.cmds
	p.cmds = nil
	p.cmdMu.Unlock()

	for _, cmd := range queue {
		var err error
		switch cmd.kind {
		case winHKCmdRegister:
			ok, _, callErr := procRegisterHotKey.Call(0, uintptr(cmd.numID), uintptr(cmd.mods), uintptr(cmd.vk))
			if ok == 0 {
				err = fmt.Errorf("RegisterHotKey failed: %w", callErr)
			}
		case winHKCmdUnregister:
			ok, _, callErr := procUnregisterHotKey.Call(0, uintptr(cmd.numID))
			if ok == 0 {
				err = fmt.Errorf("UnregisterHotKey failed: %w", callErr)
			}
		case winHKCmdUnregisterAll:
			p.mu.RLock()
			ids := make([]uint32, 0, len(p.byNumID))
			for numID := range p.byNumID {
				ids = append(ids, numID)
			}
			p.mu.RUnlock()
			for _, numID := range ids {
				procUnregisterHotKey.Call(0, uintptr(numID))
			}
		}
		if cmd.reply != nil {
			cmd.reply <- err
		}
	}
}

func (p *WindowsHotkeyProvider) sendCommand(cmd winHotkeyCmd) error {
	p.ensureLoop()
	cmd.reply = make(chan error, 1)

	p.cmdMu.Lock()
	p.cmds = append(p.cmds, cmd)
	p.cmdMu.Unlock()

	for i := 0; i < 10; i++ {
		ok, _, _ := procPostThreadMessage.Call(uintptr(p.threadID), wmAppCmd, 0, 0)
		if ok != 0 {
			return <-cmd.reply
		}
		runtime.Gosched()
	}
	return errors.New("PostThreadMessageW failed to wake Windows hotkey thread")
}

func (p *WindowsHotkeyProvider) Register(id string, combo string, callback HotkeyCallback) error {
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

	vk, ok := windowsVirtualKey(spec.Key)
	if !ok {
		return fmt.Errorf("unsupported Windows key %q", spec.Key)
	}
	mods := windowsHotkeyModifiers(spec.Modifiers) | winModNoRepeat

	p.mu.Lock()
	if existing, exists := p.byID[id]; exists {
		delete(p.byID, id)
		delete(p.byNumID, existing.numID)
		p.mu.Unlock()
		_ = p.sendCommand(winHotkeyCmd{kind: winHKCmdUnregister, numID: existing.numID})
		p.mu.Lock()
	}

	numID := p.nextID
	p.nextID++
	entry := &winHotkeyEntry{
		id:       id,
		numID:    numID,
		combo:    spec.Normalized,
		callback: callback,
	}
	p.byID[id] = entry
	p.byNumID[numID] = entry
	p.mu.Unlock()

	if err := p.sendCommand(winHotkeyCmd{
		kind:  winHKCmdRegister,
		numID: numID,
		mods:  mods,
		vk:    vk,
	}); err != nil {
		p.mu.Lock()
		delete(p.byID, id)
		delete(p.byNumID, numID)
		p.mu.Unlock()
		return err
	}

	return nil
}

func (p *WindowsHotkeyProvider) Unregister(id string) error {
	p.mu.Lock()
	entry, exists := p.byID[id]
	if !exists {
		p.mu.Unlock()
		return nil
	}
	delete(p.byID, id)
	delete(p.byNumID, entry.numID)
	p.mu.Unlock()

	return p.sendCommand(winHotkeyCmd{
		kind:  winHKCmdUnregister,
		numID: entry.numID,
	})
}

func (p *WindowsHotkeyProvider) UnregisterAll() error {
	p.mu.Lock()
	if len(p.byID) == 0 {
		p.mu.Unlock()
		return nil
	}
	ids := make([]uint32, 0, len(p.byNumID))
	for numID := range p.byNumID {
		ids = append(ids, numID)
	}
	p.byID = make(map[string]*winHotkeyEntry)
	p.byNumID = make(map[uint32]*winHotkeyEntry)
	p.mu.Unlock()

	var firstErr error
	for _, numID := range ids {
		if err := p.sendCommand(winHotkeyCmd{kind: winHKCmdUnregister, numID: numID}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func windowsHotkeyModifiers(mods ModifierMask) uint32 {
	var out uint32
	if mods&ModAlt != 0 {
		out |= winModAlt
	}
	if mods&ModCtrl != 0 {
		out |= winModCtrl
	}
	if mods&ModShift != 0 {
		out |= winModShift
	}
	if mods&ModSuper != 0 {
		out |= winModWin
	}
	return out
}

var windowsVKTable = map[string]uint32{
	"Backspace":   0x08,
	"Tab":         0x09,
	"Enter":       0x0D,
	"CapsLock":    0x14,
	"Escape":      0x1B,
	"Space":       0x20,
	"PageUp":      0x21,
	"PageDown":    0x22,
	"End":         0x23,
	"Home":        0x24,
	"Left":        0x25,
	"Up":          0x26,
	"Right":       0x27,
	"Down":        0x28,
	"PrintScreen": 0x2C,
	"Insert":      0x2D,
	"Delete":      0x2E,
	";":           0xBA,
	"=":           0xBB,
	",":           0xBC,
	"-":           0xBD,
	".":           0xBE,
	"/":           0xBF,
	"`":           0xC0,
	"[":           0xDB,
	`\`:           0xDC,
	"]":           0xDD,
	"'":           0xDE,
}

func windowsVirtualKey(key string) (uint32, bool) {
	if len(key) == 1 {
		c := key[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return uint32(c), true
		}
	}
	if len(key) >= 2 && key[0] == 'F' {
		n := 0
		valid := true
		for i := 1; i < len(key); i++ {
			if key[i] < '0' || key[i] > '9' {
				valid = false
				break
			}
			n = n*10 + int(key[i]-'0')
		}
		if valid && n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1), true
		}
	}
	vk, ok := windowsVKTable[key]
	return vk, ok
}
