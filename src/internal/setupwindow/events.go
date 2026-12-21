package setupwindow

import (
	"bytes"
	"encoding/binary"
	"github.com/gdamore/tcell/v2"
	"time"
	"unsafe"
)

// SDL_Event is a 56-byte union on supported targets. Read scalar fields from
// their SDL2 wire offsets; reserve pointer alignment for events carrying data.
type event [7]uint64

func (e *event) bytes() []byte { return unsafe.Slice((*byte)(unsafe.Pointer(e)), 56) }
func modifiers(m uint16) tcell.ModMask {
	var v tcell.ModMask
	if m&0x3 != 0 {
		v |= tcell.ModShift
	}
	if m&0xc0 != 0 {
		v |= tcell.ModCtrl
	}
	if m&0x300 != 0 {
		v |= tcell.ModAlt
	}
	if m&0xc00 != 0 {
		v |= tcell.ModMeta
	}
	return v
}

const scanMask = 1 << 30

// RepeatSpace marks the committed space associated with a repeated SDL keydown.
const RepeatSpace tcell.Key = -4093

const repeatBackspace tcell.Key = -4095

var keys = map[int32]tcell.Key{
	8: tcell.KeyBackspace2, 9: tcell.KeyTab, 13: tcell.KeyEnter, 27: tcell.KeyEscape, 127: tcell.KeyDelete,
	scanMask | 73: tcell.KeyInsert, scanMask | 74: tcell.KeyHome, scanMask | 75: tcell.KeyPgUp, scanMask | 77: tcell.KeyEnd, scanMask | 78: tcell.KeyPgDn,
	scanMask | 79: tcell.KeyRight, scanMask | 80: tcell.KeyLeft, scanMask | 81: tcell.KeyDown, scanMask | 82: tcell.KeyUp, scanMask | 88: tcell.KeyEnter,
}

func (h *host) key(sym int32, mod tcell.ModMask) {
	// Text (including dead keys, AltGr and IME commits) comes from TEXTINPUT.
	// Use KEYDOWN exclusively for non-text actions and control shortcuts.
	if sym == 'd' && mod&tcell.ModAlt != 0 && mod&tcell.ModCtrl == 0 {
		// Some keyboard layouts reserve Alt combinations and emit no TEXTINPUT.
		h.screen.PostEventWait(tcell.NewEventKey(tcell.KeyRune, 'd', mod))
		return
	}
	ctrl := mod&tcell.ModCtrl != 0 && mod&tcell.ModAlt == 0
	if ctrl && sym == 'v' || mod == tcell.ModShift && sym == scanMask|73 {
		p := h.api.clipboard()
		if p == nil {
			return
		}
		defer h.api.free(unsafe.Pointer(p))
		n := h.api.strlen(p)
		h.screen.PostEventWait(tcell.NewEventPaste(true))
		for _, r := range unsafe.String(p, n) {
			h.screen.PostEventWait(tcell.NewEventKey(tcell.KeyRune, r, 0))
		}
		h.screen.PostEventWait(tcell.NewEventPaste(false))
		return
	}
	k, ok := keys[sym]
	if sym == 9 && mod&tcell.ModShift != 0 {
		k = tcell.KeyBacktab
	}
	if ctrl && sym >= 'a' && sym <= 'z' {
		k = tcell.KeyCtrlA + tcell.Key(sym-'a')
		ok = true
	}
	if sym >= scanMask|58 && sym <= scanMask|69 {
		k = tcell.KeyF1 + tcell.Key(sym-(scanMask|58))
		ok = true
	}
	if ok {
		h.screen.PostEventWait(tcell.NewEventKey(k, 0, mod))
	}
}
func (h *host) mouse(wheel tcell.ButtonMask) {
	if h.last == nil || h.last.cols != h.cols || h.last.rows != h.rows {
		return // Wait until the displayed cell positions match the new grid.
	}
	w, height := gridExtent(h.width, h.height, h.cols, h.rows, h.scale)
	x, y := cellAt(h.mx, w, h.cols), cellAt(h.my, height, h.rows)
	h.screen.PostEventWait(tcell.NewEventMouse(x, y, h.buttons|wheel, modifiers(uint16(h.api.mods()))))
}
func (h *host) dispatch(e *event) {
	b := e.bytes()
	u32 := binary.LittleEndian.Uint32
	typ := u32(b)
	switch typ {
	case 0x100:
		h.closeRequest()
	case 0x200: // SDL_WindowEvent
		switch b[12] {
		case 3, 9:
			h.exposed = true // exposed/restored
		case 5, 6, 18:
			h.resize()
		case 12:
			h.focus = true
			h.sampleAgain = true
		case 13:
			h.focus = false
			h.buttons = 0
			h.keyMods = 0
			h.keyboardModifiers = 0
			h.verticalHeld = 0
			h.textStroke = tcell.KeyRune
			h.action(h.blur)
		case 14:
			h.closeRequest()
		}
	case 0x300, 0x301:
		// SDL_SCANCODE_F13 and F14 have no text or SETUP commands.
		if scan := u32(b[16:]); scan == 104 || scan == 105 {
			mask := uint8(1 << (scan - 104))
			if typ == 0x300 && h.focus {
				h.keyboardModifiers |= mask
			} else {
				h.keyboardModifiers &^= mask
			}
			return
		}
		h.keyMods = modifiers(binary.LittleEndian.Uint16(b[24:]))
		h.textStroke = tcell.KeyRune
		sym := int32(u32(b[20:]))
		if h.focus && (sym == scanMask|81 || sym == scanMask|82) && (h.keyMods == 0 || typ == 0x301 && h.verticalHeld != 0) {
			key := keys[sym]
			bit := uint8(1)
			if key == tcell.KeyDown {
				bit = 2
			}
			down, repeated := typ == 0x300, b[13] != 0
			if !down {
				h.verticalHeld &^= bit
			} else if !repeated {
				h.verticalHeld |= bit
			}
			h.action(func() { h.navigation.VerticalKey(key, down, repeated, time.Now()) })
			return
		}
		if h.focus && typ == 0x300 {
			if b[13] != 0 {
				switch sym {
				case ' ':
					h.textStroke = RepeatSpace
				case 27, 13, scanMask | 88:
					return
				case 8:
					h.screen.PostEventWait(tcell.NewEventKey(repeatBackspace, 0, h.keyMods))
					return
				}
			}
			// TEXTINPUT supplies the actual glyph, including Shift+=. SDL
			// keypad keycodes use scancodes and cannot match these ASCII keys.
			if (sym == '+' || sym == '=' || sym == '-') && h.keyMods&^tcell.ModShift == 0 {
				h.textStroke = scalePress
				if b[13] != 0 {
					h.textStroke = scaleRepeat
				}
			}
			h.key(sym, h.keyMods)
		}
	case 0x303:
		if !h.focus {
			return
		}
		// Ctrl+Alt can be a printable AltGr character.
		text := b[12:44]
		if end := bytes.IndexByte(text, 0); end >= 0 {
			text = text[:end]
		}
		stroke := h.textStroke
		h.textStroke = tcell.KeyRune
		for _, r := range string(text) {
			if (r == 'd' || r == 'D') && h.keyMods&tcell.ModAlt != 0 && h.keyMods&tcell.ModCtrl == 0 {
				continue
			}
			if r >= 32 {
				key := tcell.KeyRune
				if stroke == RepeatSpace && len(text) == 1 && r == ' ' {
					key = stroke
				}
				if (stroke == scalePress || stroke == scaleRepeat) && len(text) == 1 && (r == '+' || r == '=' || r == '-') {
					key = stroke
				}
				h.screen.PostEventWait(tcell.NewEventKey(key, r, h.keyMods))
			}
		}
	case 0x400, 0x401, 0x402:
		if !h.focus {
			return
		}
		h.mx, h.my = int(int32(u32(b[20:]))), int(int32(u32(b[24:])))
		if (typ == 0x401 || typ == 0x400 && (int32(u32(b[28:])) != 0 || int32(u32(b[32:])) != 0)) && h.mouseActivity != nil {
			h.mouseActivity()
		}
		if typ != 0x400 {
			button := map[byte]tcell.ButtonMask{1: tcell.Button1, 2: tcell.Button3, 3: tcell.Button2}[b[16]]
			if typ == 0x401 {
				h.buttons |= button
			} else {
				h.buttons &^= button
			}
		}
		h.mouse(0)
	case 0x403:
		if !h.focus {
			return
		}
		x, y := int32(u32(b[16:])), int32(u32(b[20:]))
		if u32(b[24:]) == 1 {
			x, y = -x, -y
		}
		var wheel tcell.ButtonMask
		if y > 0 {
			wheel = tcell.WheelUp
		} else if y < 0 {
			wheel = tcell.WheelDown
		}
		if x > 0 {
			wheel |= tcell.WheelRight
		} else if x < 0 {
			wheel |= tcell.WheelLeft
		}
		if wheel != 0 {
			if h.mouseActivity != nil {
				h.mouseActivity()
			}
			h.mouse(wheel)
		}
	case 0x1000, 0x1001: // SDL_DROPFILE / SDL_DROPTEXT strings belong to the receiver.
		h.api.free(*(*unsafe.Pointer)(unsafe.Pointer(&b[8])))
	}
}

// UIRefreshKey wakes tview for an asynchronous preview result without
// changing the active input device or its contextual hints.
const UIRefreshKey tcell.Key = -4100
