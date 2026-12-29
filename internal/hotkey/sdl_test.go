package hotkey

import (
	"slices"
	"testing"

	"minecraft-input-guard/internal/config"
	"minecraft-input-guard/internal/game"
)

func TestSDLRedirectPairsStayOnOriginalWindow(t *testing.T) {
	for _, tc := range []struct {
		key, message, scan uint16
		mods               config.Modifiers
	}{
		{RightShift, 0x10, 0x36, 0}, {Space, Space, 0x39, config.Shift},
	} {
		var s SDLRedirect
		w := game.Window{Handle: 42}
		target := func() game.Window { return w }
		var got []KeyEvent
		post := func(dest game.Window, e KeyEvent) bool {
			if dest.Handle != 42 {
				t.Fatalf("forwarded release to %+v", dest)
			}
			got = append(got, e)
			return true
		}
		e := KeyEvent{Key: tc.key, Extended: true}
		if !s.Event(e, tc.mods, target, post) {
			t.Fatal("down not handled")
		}
		w.Handle++
		if !s.Event(e, 0, target, post) {
			t.Fatal("repeat escaped")
		}
		e.Up = true
		if !s.Event(e, 0, target, post) {
			t.Fatal("release escaped")
		}
		s.Release(post)
		want := []KeyEvent{{Key: tc.message, Scan: tc.scan}, {Key: tc.message, Scan: tc.scan, Up: true}}
		if s.RightHeld() || !slices.Equal(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

func TestSDLRedirectPassThrough(t *testing.T) {
	for _, tc := range []struct {
		key  uint16
		mods config.Modifiers
	}{
		{LeftShift, 0}, {Space, 0}, {'W', config.Shift}, {RightShift, config.Alt},
		{RightShift, config.Ctrl}, {Space, config.Shift | config.Win}, {Space, config.Shift | config.Ctrl},
	} {
		var s SDLRedirect
		e := KeyEvent{Key: tc.key}
		post := func(game.Window, KeyEvent) bool { t.Fatal("unexpected post"); return true }
		target := func() game.Window { return game.Window{Handle: 1} }
		if s.Event(e, tc.mods, target, post) || s.Event(e, config.Shift, target, post) {
			t.Fatal("native press intercepted")
		}
		e.Up = true
		if s.Event(e, 0, target, post) {
			t.Fatal("native release intercepted")
		}
	}
}

func TestSDLRedirectFailureAndShutdown(t *testing.T) {
	var s SDLRedirect
	var w game.Window
	target := func() game.Window { return w }
	var events []KeyEvent
	post := func(_ game.Window, e KeyEvent) bool {
		events = append(events, e)
		return len(events) > 1
	}
	down, up := KeyEvent{Key: RightShift}, KeyEvent{Key: RightShift, Up: true}
	if s.Event(down, 0, target, post) {
		t.Fatal("no target")
	}
	w.Handle = 7
	if s.Event(down, 0, target, post) || s.Event(up, 0, target, post) || len(events) != 0 {
		t.Fatal("adopted press from another window")
	}
	if s.Event(down, 0, target, post) || s.Event(up, 0, target, post) {
		t.Fatal("swallowed native key on post failure")
	}
	if !s.Event(down, 0, target, post) || !s.RightHeld() {
		t.Fatal("next press was not handled")
	}
	s.Release(post)
	if len(events) != 3 || !events[2].Up || s.RightHeld() {
		t.Fatalf("missing shutdown release: %+v", events)
	}
}

func TestDoNotAdoptSpaceHeldAtStartup(t *testing.T) {
	s := NewSDLRedirect(func(key uint8) bool { return key == Space })
	target := func() game.Window { return game.Window{Handle: 1} }
	post := func(game.Window, KeyEvent) bool { t.Fatal("intercepted a key held at startup"); return true }
	for _, up := range []bool{false, true} {
		if s.Event(KeyEvent{Key: Space, Up: up}, config.Shift, target, post) {
			t.Fatal("swallowed part of existing press")
		}
	}
}
