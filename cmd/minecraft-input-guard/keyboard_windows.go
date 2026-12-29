package main

import (
	"sync/atomic"
	"time"

	"minecraft-input-guard/internal/config"
	"minecraft-input-guard/internal/game"
	"minecraft-input-guard/internal/hotkey"
	"minecraft-input-guard/internal/ime"
	"minecraft-input-guard/internal/win32"
)

type inputState struct {
	window       game.Window
	mode         game.MouseMode
	readyProfile uintptr
	revision     uint64
}

// keyboard runs on the desktop's message thread. The IME monitor publishes
// readiness from its own goroutine so the low-level hook never waits on IME I/O.
type keyboard struct {
	shortcuts    *hotkey.Filter
	ime          bool
	shiftFix     bool
	inventoryKey uint8
	state        atomic.Pointer[inputState]
	notify       func()

	revision      atomic.Uint64
	inventory     atomic.Pointer[game.InventoryHint]
	menuSwitch    atomic.Pointer[game.Window]
	stats         keyboardStats
	redirect      hotkey.SDLRedirect
	inventoryDown bool

	sampler      sampler
	pending      hotkey.Deferred
	replayTarget game.Window
	replayed     [256]bool
	lateReleases []hotkey.KeyEvent
}

// Counters are drained by the monitor. No formatting or disk I/O on the hook.
type keyboardStats struct {
	deferred, replayed, dropped, redirected, postFailures atomic.Uint32
}

func (s *keyboardStats) report(logf func(string, ...any)) {
	d, r, lost := s.deferred.Swap(0), s.replayed.Swap(0), s.dropped.Swap(0)
	sdl, failed := s.redirected.Swap(0), s.postFailures.Swap(0)
	if d|r|lost|sdl|failed != 0 {
		logf("input events deferred=%d replayed=%d discarded=%d SDL redirects=%d post failures=%d", d, r, lost, sdl, failed)
	}
}

func (k *keyboard) event(event hotkey.KeyEvent, replay bool) bool {
	if replay {
		return k.filterReplay(event)
	}
	if event.Key == 0x10 && (event.Scan == 0x36 || event.Scan == 0xE036) {
		event.Key = hotkey.RightShift
	}
	block, mask := k.shortcuts.Event(uint8(event.Key), event.Up, k.modifiers, func() bool {
		return win32.MinecraftWindow(win32.Foreground()).Handle != 0
	})
	if mask {
		win32.MaskStartMenu()
	}
	if block || !k.ime {
		return block
	}
	if k.shiftFix && (event.Key == hotkey.RightShift || event.Key == hotkey.Space) {
		if k.redirect.Event(event, k.modifiers(), k.sdlTarget, k.postSDL) {
			return true
		}
	}
	if event.Up && (event.Key == hotkey.LeftShift || event.Key == hotkey.RightShift || event.Key == 0x10) {
		// A Shift release can switch Pinyin back to composition mode.
		// Require a fresh monitor sample before passing the next plain key.
		if w, mode := k.sampler.read(time.Now()); w.Handle != 0 && ime.IsManagedProfile((win32.Input{}).Layout(w)) {
			switch mode {
			case game.MouseCaptured:
				k.revision.Add(1)
			case game.MouseReleased:
				k.menuSwitch.Store(&w)
			}
		}
	}
	inventory := k.inventoryKey != 0 && event.Key == uint16(k.inventoryKey)
	first := inventory && !event.Up && !k.inventoryDown
	if inventory {
		k.inventoryDown = !event.Up
	}
	if !hotkey.CompositionKey(event.Key) {
		if first {
			w, mode := k.sampler.read(time.Now())
			if mode == game.MouseCaptured {
				k.hintInventory(w)
			}
		}
		return false
	}

	window, ready := k.scope()
	if event.Up {
		k.replayed[event.Key] = false
	}
	delay := window.Handle != 0 && k.pending.ShouldDelay(ready, k.modifiers())
	block = k.pending.Event(event, delay)
	if block && delay && !event.Up {
		k.stats.deferred.Add(1)
	}
	if first && !block && window.Handle != 0 {
		k.hintInventory(window)
	}
	if ready && k.pending.Pending() {
		k.notify()
	}
	return block
}

func (k *keyboard) modifiers() config.Modifiers {
	mods := win32.Modifiers()
	if k.redirect.RightHeld() {
		mods |= config.Shift
	}
	return mods
}

func (k *keyboard) hintInventory(w game.Window) {
	if !hasSystemModifier() {
		k.inventory.Store(&game.InventoryHint{Window: w, At: time.Now()})
	}
}

func (k *keyboard) sdlTarget() game.Window {
	w, mode := k.sampler.read(time.Now())
	if mode != game.MouseCaptured || !ime.IsManagedProfile((win32.Input{}).Layout(w)) || !win32.NeedsShiftFix(w) {
		return game.Window{}
	}
	return w
}

func (k *keyboard) postSDL(w game.Window, e hotkey.KeyEvent) bool {
	if err := win32.PostSDLKey(w, e); err != nil {
		k.stats.postFailures.Add(1)
		return false
	}
	if !e.Up {
		k.stats.redirected.Add(1)
	}
	return true
}

func (k *keyboard) scope() (game.Window, bool) {
	window, mode := k.sampler.read(time.Now())
	if mode != game.MouseCaptured {
		window = game.Window{}
	}
	k.pending.SetTarget(window)
	if window.Handle == 0 {
		return window, false
	}
	profile := (win32.Input{}).Layout(window)
	if profile != 0 && !ime.IsManagedProfile(profile) {
		return window, true
	}
	state := k.state.Load()
	return window, profile != 0 && state != nil && state.window == window &&
		state.mode == game.MouseCaptured && state.readyProfile == profile && state.revision == k.revision.Load()
}

func (k *keyboard) flush() {
	if len(k.lateReleases) != 0 {
		keys := k.lateReleases
		k.lateReleases = nil
		win32.ReplayKeys(keys)
	}
	if !k.pending.Pending() {
		return
	}
	window, ready := k.scope()
	if !ready || !k.pending.Pending() {
		return
	}
	if hasSystemModifier() {
		k.stats.dropped.Add(1)
		k.pending.Discard()
		return
	}
	k.pending.Flush(func(_ game.Window, keys []hotkey.KeyEvent) int {
		if win32.Foreground() != window.Handle {
			return 0
		}
		k.replayTarget = window
		count := win32.ReplayKeys(keys)
		k.stats.dropped.Add(uint32(len(keys) - count))
		return count
	})
}

func (k *keyboard) filterReplay(event hotkey.KeyEvent) bool {
	if event.Up {
		accepted := k.replayed[event.Key]
		k.replayed[event.Key] = false
		return !accepted
	}
	// SendInput can deliver later than the initial focus check. Drop the
	// replay here if another app or a Minecraft menu took over in between.
	window, mode := k.sampler.read(time.Now())
	mods := k.modifiers()
	accepted := window == k.replayTarget && mode == game.MouseCaptured && k.pending.CanReplay(event.Key, mods)
	if accepted {
		k.stats.replayed.Add(1)
		if uint16(k.inventoryKey) == event.Key {
			k.hintInventory(window)
		}
	} else {
		k.stats.dropped.Add(1)
	}
	if release, late := k.pending.ReplayDown(event.Key, accepted); late {
		k.lateReleases = append(k.lateReleases, release)
		k.notify()
	}
	k.replayed[event.Key] = accepted
	return !accepted
}

func hasSystemModifier() bool {
	return win32.Modifiers()&(config.Win|config.Ctrl|config.Alt) != 0
}
