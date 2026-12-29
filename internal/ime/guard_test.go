package ime

import (
	"errors"
	"testing"
	"time"

	"minecraft-input-guard/internal/game"
)

const (
	us       = 0x04090409
	pinyin   = 0x08040804
	japanese = 0x04110411
)

type fakeInput struct {
	layout, pendingLayout  uintptr
	mode                   uintptr
	local, exists          bool
	delay, ignoreLayout    bool
	changes, closes, opens int
	modeFailures           int
	writeFailures, ignored int
	writes                 int
}

func (f *fakeInput) Exists(game.Window) bool    { return f.exists }
func (f *fakeInput) Layout(game.Window) uintptr { return f.layout }
func (f *fakeInput) LocalLayouts() bool         { return f.local }
func (f *fakeInput) USLayout() uintptr          { return us }
func (f *fakeInput) IMEMode(game.Window, uintptr) (uintptr, error) {
	if f.modeFailures > 0 {
		f.modeFailures--
		return 0, errors.New("game thread is busy")
	}
	return f.mode, nil
}
func (f *fakeInput) SetLayout(_ game.Window, layout uintptr) error {
	if !f.local {
		return errors.New("layout is global")
	}
	f.changes++
	switch {
	case f.delay:
		f.pendingLayout = layout
	case !f.ignoreLayout:
		f.layout = layout
	}
	return nil
}
func (f *fakeInput) SetIMEMode(_ game.Window, _, mode uintptr) error {
	f.writes++
	if f.writeFailures > 0 {
		f.writeFailures--
		return errors.New("IME busy")
	}
	if f.ignored > 0 {
		f.ignored--
		return nil
	}
	f.mode = mode
	if mode == 0 {
		f.closes++
	} else {
		f.opens++
	}
	return nil
}

var gameWindow = game.Window{Handle: 1, Thread: 2, PID: 3}

func capture(g *Guard, at time.Time) {
	g.Observe(gameWindow, game.MouseCaptured, at)
	g.Observe(gameWindow, game.MouseCaptured, at.Add(25*time.Millisecond))
}

func TestSuppressAndRestoreBothIMEsWithoutGlobalLayoutChanges(t *testing.T) {
	for _, c := range []struct{ profile, mode uintptr }{{pinyin, 1025}, {japanese, 1}} {
		f := &fakeInput{layout: c.profile, mode: c.mode, exists: true}
		g := Guard{Input: f, UseLocalLayout: true}
		now := time.Now()
		capture(&g, now)
		if f.mode != 0 || f.closes != 1 || f.changes != 0 || f.layout != c.profile {
			t.Fatalf("profile %#x was not suspended in place: %+v", c.profile, f)
		}
		g.Observe(gameWindow, game.MouseReleased, now.Add(time.Second))
		if f.mode != c.mode || f.opens != 1 || f.layout != c.profile {
			t.Fatalf("profile %#x was not restored: %+v", c.profile, f)
		}
	}
}

func TestDirectInputRemainsDirectAfterBlur(t *testing.T) {
	f := &fakeInput{layout: japanese, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	f.mode = 1
	g.Observe(gameWindow, game.MouseCaptured, now.Add(time.Second))
	g.Observe(game.Window{}, game.MouseUnknown, now.Add(2*time.Second))
	if f.mode != 0 || f.opens != 0 || f.closes != 1 {
		t.Fatalf("original direct input was not preserved: %+v", f)
	}
}

func TestRestoreOriginalLocalLayoutOnExit(t *testing.T) {
	f := &fakeInput{layout: japanese, local: true, exists: true}
	g := Guard{Input: f, UseLocalLayout: true}
	now := time.Now()
	capture(&g, now)
	if f.layout != us {
		t.Fatalf("gameplay layout is %#x, want %#x", f.layout, us)
	}
	g.Observe(gameWindow, game.MouseCaptured, now.Add(time.Second))
	g.Restore()
	if f.layout != japanese || f.changes != 2 {
		t.Fatalf("original layout was not restored: %+v", f)
	}
}

func TestReleaseBeforePostedSwitchIsDelivered(t *testing.T) {
	f := &fakeInput{layout: pinyin, local: true, exists: true, delay: true}
	g := Guard{Input: f, UseLocalLayout: true}
	now := time.Now()
	capture(&g, now)
	g.Observe(gameWindow, game.MouseReleased, now.Add(50*time.Millisecond))
	if f.pendingLayout != pinyin || f.changes != 2 {
		t.Fatalf("restoration was not queued after the pending change: %+v", f)
	}
}

func TestRejectedLayoutRequestFallsBackToIME(t *testing.T) {
	f := &fakeInput{layout: pinyin, local: true, exists: true, mode: 1025, ignoreLayout: true}
	g := Guard{Input: f, UseLocalLayout: true}
	now := time.Now()
	capture(&g, now)
	g.Observe(gameWindow, game.MouseCaptured, now.Add(time.Second))
	if f.mode != 0 || f.closes != 1 {
		t.Fatalf("IME fallback was not activated: %+v", f)
	}
}

func TestRestoreDoesNotOverwriteAnotherProfile(t *testing.T) {
	f := &fakeInput{layout: pinyin, local: true, exists: true}
	g := Guard{Input: f, UseLocalLayout: true}
	capture(&g, time.Now())
	f.layout = japanese
	g.Restore()
	if f.layout != japanese || f.changes != 1 {
		t.Fatalf("manually selected profile was overwritten: %+v", f)
	}
}

func TestRetryWhenWorldLoadingDelaysIMEQuery(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true, modeFailures: 1}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	if f.closes != 0 {
		t.Fatalf("IME mode changed without a successful snapshot: %+v", f)
	}
	g.Observe(gameWindow, game.MouseCaptured, now.Add(time.Second))
	if f.mode != 0 || f.closes != 1 {
		t.Fatalf("IME mode was not suspended after the game became responsive: %+v", f)
	}
	g.Observe(gameWindow, game.MouseReleased, now.Add(2*time.Second))
	if f.mode != 1025 {
		t.Fatalf("original IME mode was not restored: %+v", f)
	}
}

func TestMenuSnapshotBeforeSDLDetachesIME(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	g.Observe(gameWindow, game.MouseReleased, now)
	f.mode = 0 // detached input context
	capture(&g, now.Add(25*time.Millisecond))
	if g.ReadyProfile() != pinyin || f.writes != 0 {
		t.Fatal("did not accept already-direct gameplay input")
	}
	g.Observe(gameWindow, game.MouseReleased, now.Add(time.Second))
	if f.mode != 1025 {
		t.Fatal("remembered the detached IME instead of the menu mode")
	}
	g.Observe(gameWindow, game.MouseReleased, now.Add(time.Second+verifyInterval))
	f.mode = 0 // user switched to English in the menu
	g.Observe(gameWindow, game.MouseReleased, now.Add(3*time.Second))
	capture(&g, now.Add(3100*time.Millisecond))
	f.mode = 1025 // Shift toggled Pinyin just before opening chat
	g.Observe(gameWindow, game.MouseReleased, now.Add(4*time.Second))
	if f.mode != 0 {
		t.Fatal("lost the user's English preference")
	}
}

func TestEmptyMenuDoesNotForceChatIntoEnglish(t *testing.T) {
	f := &fakeInput{layout: pinyin, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	g.Observe(gameWindow, game.MouseReleased, now)
	capture(&g, now.Add(25*time.Millisecond))
	f.mode = 1025 // opening the first text field reattaches a native IME
	g.Observe(gameWindow, game.MouseReleased, now.Add(time.Second))
	if f.mode != 1025 || f.writes != 0 {
		t.Fatal("treated a detached menu as a choice to type in English")
	}
}

func TestRestoreReadbackRetriesAndStops(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	f.modeFailures, f.writeFailures, f.ignored = 1, 1, 1
	release := now.Add(time.Second)
	for n := 0; n < 6; n++ {
		g.Observe(gameWindow, game.MouseReleased, release.Add(time.Duration(n)*100*time.Millisecond))
	}
	if f.mode != 1025 || f.opens != 1 || f.writes != 4 || g.change != nil {
		t.Fatalf("unconfirmed restore: %+v, pending %+v", f, g.change)
	}
	f.mode = 0
	g.Observe(gameWindow, game.MouseReleased, release.Add(time.Second))
	if f.writes != 4 || f.mode != 0 {
		t.Fatal("overwrote a manual mode change after confirmation")
	}
}

func TestRestoreIsBoundedAndRespectsProfileChanges(t *testing.T) {
	for _, switchProfile := range []bool{false, true} {
		f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
		g := Guard{Input: f}
		now := time.Now()
		capture(&g, now)
		f.ignored = 100
		for n := 0; n < 40; n++ {
			if n == 1 && switchProfile {
				f.layout = japanese
			}
			g.Observe(gameWindow, game.MouseReleased, now.Add(time.Second+time.Duration(n)*50*time.Millisecond))
		}
		if f.writes > 4 || switchProfile && f.writes != 2 || g.change != nil {
			t.Fatalf("restore loop failed to stop: %+v", f)
		}
	}
}

func TestManualChangeDuringRestoreWins(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	g.Observe(gameWindow, game.MouseReleased, now.Add(100*time.Millisecond))
	f.mode = 0
	g.MenuSwitch(gameWindow)
	g.Observe(gameWindow, game.MouseReleased, now.Add(150*time.Millisecond))
	if f.mode != 0 || f.opens != 1 || g.change != nil {
		t.Fatalf("overwrote manual switch: %+v", f)
	}
}

func TestRecaptureDuringRestoreKeepsOriginalSnapshot(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	f.ignored = 1
	g.Observe(gameWindow, game.MouseReleased, now.Add(100*time.Millisecond))
	capture(&g, now.Add(125*time.Millisecond))
	g.Observe(gameWindow, game.MouseReleased, now.Add(200*time.Millisecond))
	if f.mode != 1025 || f.opens != 1 {
		t.Fatalf("re-snapshotted forced mode: %+v", f)
	}
}

func TestRestoreModeAfterDelayedLayoutSwitch(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true, local: true}
	g := Guard{Input: f, UseLocalLayout: true}
	now := time.Now()
	capture(&g, now)
	g.Observe(gameWindow, game.MouseCaptured, now.Add(50*time.Millisecond))
	f.delay = true
	f.mode = 0
	g.Observe(gameWindow, game.MouseReleased, now.Add(100*time.Millisecond))
	if f.pendingLayout != pinyin || f.writes != 0 {
		t.Fatal("wrote IME state before profile was active")
	}
	f.layout = f.pendingLayout
	g.Observe(gameWindow, game.MouseReleased, now.Add(150*time.Millisecond))
	if f.mode != 1025 || f.changes != 2 {
		t.Fatalf("profile's previous mode not restored: %+v", f)
	}
}

func TestInventoryPausesGuardAndBlurRestores(t *testing.T) {
	f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	g.Observe(gameWindow, game.MouseInventory, now.Add(time.Second))
	if f.mode != 0 || f.opens != 0 || g.ReadyProfile() != 0 {
		t.Fatal("inventory should leave direct mode intact without gating input")
	}
	capture(&g, now.Add(2*time.Second))
	g.Observe(gameWindow, game.MouseInventory, now.Add(3*time.Second))
	g.Observe(game.Window{}, game.MouseUnknown, now.Add(4*time.Second))
	if f.mode != 1025 || f.opens != 1 || f.closes != 1 {
		t.Fatalf("lost original mode across inventory: %+v", f)
	}
}

func TestShiftRecheckInvalidatesStaleReadiness(t *testing.T) {
	f := &fakeInput{layout: pinyin, exists: true}
	g := Guard{Input: f}
	now := time.Now()
	capture(&g, now)
	if g.ReadyProfile() != pinyin {
		t.Fatal("expected ready")
	}
	f.mode = 1025
	g.Recheck()
	g.Observe(gameWindow, game.MouseCaptured, now.Add(50*time.Millisecond))
	if g.ReadyProfile() != 0 || f.mode != 0 {
		t.Fatal("did not promptly resuspend IME")
	}
	g.Observe(gameWindow, game.MouseCaptured, now.Add(75*time.Millisecond))
	if g.ReadyProfile() != pinyin {
		t.Fatal("readback did not reopen gate")
	}
	f.modeFailures = 1
	g.Observe(gameWindow, game.MouseCaptured, now.Add(time.Second))
	if g.ReadyProfile() != 0 {
		t.Fatal("reported ready after query failed")
	}
}

func TestDoNotReuseStaleOrForeignMenuSnapshots(t *testing.T) {
	for _, other := range []bool{false, true} {
		f := &fakeInput{layout: pinyin, mode: 1025, exists: true}
		g := Guard{Input: f}
		now := time.Now()
		w := gameWindow
		gap := time.Second
		if other {
			w.PID++
			gap = 25 * time.Millisecond
		}
		g.Observe(w, game.MouseReleased, now)
		f.mode = 0
		capture(&g, now.Add(gap))
		g.Observe(gameWindow, game.MouseReleased, now.Add(2*time.Second))
		if f.mode != 0 || f.writes != 0 {
			t.Fatal("restored a stale or unrelated snapshot")
		}
	}
}
