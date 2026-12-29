package hotkey

import (
	"slices"
	"testing"

	"minecraft-input-guard/internal/config"
	"minecraft-input-guard/internal/game"
)

func TestDeferredPressReplaysOnlyWhenReady(t *testing.T) {
	var d Deferred
	window := game.Window{Handle: 1}
	d.SetTarget(window)
	down := KeyEvent{Key: 'W', Scan: 0x11}
	up := down
	up.Up = true

	if !d.Event(down, true) || !d.Event(down, true) {
		t.Fatal("original and repeat reached the IME before the game was ready")
	}
	d.Flush(func(target game.Window, events []KeyEvent) int {
		if target != window || !slices.Equal(events, []KeyEvent{down}) {
			t.Fatalf("unexpected replay to %+v: %+v", target, events)
		}
		return len(events)
	})
	d.ReplayDown(down.Key, true)
	if d.Pending() || d.Event(up, false) {
		t.Fatal("release did not follow replayed key-down")
	}
}

func TestDeferredTapAndFocusLoss(t *testing.T) {
	var d Deferred
	d.SetTarget(game.Window{Handle: 1})
	down := KeyEvent{Key: 0x20, Scan: 0x39}
	up := down
	up.Up = true
	if !d.Event(down, true) || !d.Event(up, true) {
		t.Fatal("short tap escaped the gate")
	}
	d.Flush(func(_ game.Window, events []KeyEvent) int {
		if !slices.Equal(events, []KeyEvent{down, up}) {
			t.Fatalf("tap replay was incomplete: %+v", events)
		}
		return len(events)
	})

	d.Event(down, true)
	d.SetTarget(game.Window{})
	if d.Pending() || !d.Event(up, false) {
		t.Fatal("the pending input or its orphaned release escaped the game")
	}
	if d.Event(down, false) || d.Event(up, false) {
		t.Fatal("a later press outside Minecraft was intercepted")
	}
}

func TestReleaseArrivingBeforeReplayAcknowledgement(t *testing.T) {
	var d Deferred
	d.SetTarget(game.Window{Handle: 1})
	down := KeyEvent{Key: 'W', Scan: 0x11}
	up := down
	up.Up = true
	d.Event(down, true)
	d.Flush(func(_ game.Window, keys []KeyEvent) int { return len(keys) })
	if !d.Event(up, false) {
		t.Fatal("release reached Windows before its delayed press")
	}
	if late, ok := d.ReplayDown(down.Key, true); !ok || late != up {
		t.Fatalf("late release was not scheduled: %+v %t", late, ok)
	}
}

func TestModifierArrivingDuringReplay(t *testing.T) {
	var d Deferred
	d.SetTarget(game.Window{Handle: 1})
	d.Event(KeyEvent{Key: 'W'}, true)
	d.Event(KeyEvent{Key: 'S'}, true)
	d.Event(KeyEvent{Key: 'S', Up: true}, true)
	d.Event(KeyEvent{Key: 'X'}, true)
	d.Flush(func(_ game.Window, events []KeyEvent) int { return len(events) })
	if !d.CanReplay('W', config.Shift) || d.CanReplay('S', config.Shift) || d.CanReplay('X', config.Shift) {
		t.Fatal("Shift should preserve held movement only")
	}
	if d.CanReplay('W', config.Ctrl|config.Shift) || d.CanReplay('W', config.Win) || !d.CanReplay('S', 0) {
		t.Fatal("modifier filtering failed")
	}
	d.Event(KeyEvent{Key: 'W', Up: true}, false)
	if d.CanReplay('W', config.Shift) {
		t.Fatal("physical key released before replay")
	}
}

func TestShiftMovementNeverWaitsForIME(t *testing.T) {
	var d Deferred
	d.SetTarget(game.Window{Handle: 1})
	for _, key := range []uint16{'W', 'A', 'S', 'D', Space} {
		e := KeyEvent{Key: key}
		if d.Event(e, d.ShouldDelay(false, config.Shift)) {
			t.Errorf("delayed Shift+%d", key)
		}
		e.Up = true
		if d.Event(e, d.ShouldDelay(false, 0)) {
			t.Errorf("intercepted release of %d after Shift up", key)
		}
	}
	if !d.ShouldDelay(false, 0) || d.Pending() {
		t.Fatal("unexpected state after movement")
	}
	d.Event(KeyEvent{Key: 'X'}, true)
	if !d.ShouldDelay(true, 0) || d.ShouldDelay(true, config.Shift) {
		t.Fatal("shifted movement waited behind plain keys")
	}
}
