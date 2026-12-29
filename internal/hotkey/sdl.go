package hotkey

import (
	"minecraft-input-guard/internal/config"
	"minecraft-input-guard/internal/game"
)

const (
	RightShift = 0xA1
	LeftShift  = 0xA0
	Space      = 0x20
)

// SDLRedirect owns a press only if its initial down was successfully posted.
// Neither auto-repeat nor a change of foreground window can acquire a press
// that started elsewhere. Always send its release back to the original HWND.
type SDLRedirect struct {
	right, space redirect
}

type redirect struct {
	down   bool
	target game.Window
}

type PostKey func(game.Window, KeyEvent) bool

func NewSDLRedirect(held func(uint8) bool) SDLRedirect {
	return SDLRedirect{
		right: redirect{down: held(RightShift)},
		space: redirect{down: held(Space)},
	}
}

func (s *SDLRedirect) Event(e KeyEvent, mods config.Modifiers, target func() game.Window, post PostKey) bool {
	var r *redirect
	switch e.Key {
	case RightShift:
		r = &s.right
	case Space:
		r = &s.space
	default:
		return false
	}
	if e.Up {
		return r.release(e.Key, post)
	}
	if r.down {
		return r.target.Handle != 0
	}
	r.down = true
	if mods&(config.Win|config.Ctrl|config.Alt) != 0 || e.Key == Space && mods != config.Shift {
		return false
	}
	w := target()
	if w.Handle == 0 || !post(w, sdlEvent(e.Key, false)) {
		return false
	}
	r.target = w
	return true
}

func sdlEvent(key uint16, up bool) KeyEvent {
	if key == RightShift {
		// WM_KEYDOWN uses generic VK_SHIFT. SDL distinguishes the two
		// sides by scan code. Never set the E0 flag on the 0x36 scan.
		return KeyEvent{Key: 0x10, Scan: 0x36, Up: up}
	}
	return KeyEvent{Key: Space, Scan: 0x39, Up: up}
}

func (r *redirect) release(key uint16, post PostKey) bool {
	w := r.target
	*r = redirect{}
	if w.Handle == 0 {
		return false
	}
	post(w, sdlEvent(key, true))
	return true
}

func (s *SDLRedirect) Release(post PostKey) {
	s.right.release(RightShift, post)
	s.space.release(Space, post)
}

func (s *SDLRedirect) RightHeld() bool { return s.right.target.Handle != 0 }
