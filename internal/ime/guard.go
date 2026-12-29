package ime

import (
	"time"

	"minecraft-input-guard/internal/game"
)

const (
	checkInterval  = 100 * time.Millisecond
	layoutTimeout  = 500 * time.Millisecond
	retryInterval  = 250 * time.Millisecond
	verifyInterval = 50 * time.Millisecond
	restoreTimeout = 750 * time.Millisecond
)

type Input interface {
	Exists(game.Window) bool
	Layout(game.Window) uintptr
	LocalLayouts() bool
	USLayout() uintptr
	SetLayout(game.Window, uintptr) error
	IMEMode(game.Window, uintptr) (uintptr, error)
	SetIMEMode(game.Window, uintptr, uintptr) error
}

type Guard struct {
	Input          Input
	UseLocalLayout bool
	Report         func(string, ...any)

	window       game.Window
	seenCapture  bool
	readyProfile uintptr
	nextCheck    time.Time
	change       *change
	menu         snapshot
}

type snapshot struct {
	profile, mode uintptr
	at            time.Time
}

type change struct {
	profile   uintptr
	english   uintptr
	requested time.Time
	confirmed bool

	originalMode uintptr
	modeTouched  bool
	modeKnown    bool
	fromMenu     bool
	warned       bool
	tries        int

	restoreDeadline time.Time
	layoutPosted    bool
	restoreWrites   int
}

func (g *Guard) Observe(w game.Window, mode game.MouseMode, now time.Time) {
	if w != g.window {
		g.Restore()
		g.window = w
	}
	if w.Handle == 0 || mode != game.MouseCaptured {
		g.seenCapture = false
		g.readyProfile = 0
		if w.Handle != 0 && mode == game.MouseReleased {
			g.released(now)
		}
		return
	}
	if !g.seenCapture {
		g.seenCapture = true
		g.nextCheck = time.Time{}
		if c := g.change; c != nil && !c.restoreDeadline.IsZero() {
			// A quick re-capture must not learn our own temporary direct
			// mode as the user's preference while restoration is pending.
			c.restoreDeadline = time.Time{}
			c.restoreWrites = 0
			c.layoutPosted = false
			c.warned = false
			g.log("capture resumed before restore confirmation; kept original input state")
		}
		return
	}
	if now.Before(g.nextCheck) {
		return
	}
	g.nextCheck = now.Add(checkInterval)
	g.update(now)
}

// Recheck invalidates a stale ready flag after an IME toggle. Only the
// monitor calls this method, never the low-level keyboard hook.
func (g *Guard) Recheck() {
	g.readyProfile = 0
	g.nextCheck = time.Time{}
}

// A user switching input in a menu takes priority over any mode retries.
// Keep a pending layout switch until the original profile is back.
func (g *Guard) MenuSwitch(w game.Window) {
	if g.window != w {
		return
	}
	if c := g.change; c != nil && c.restoreWrites != 0 {
		g.log("stopped mode restore after menu input change")
		g.change = nil
	}
	// The next successful menu sample can now explicitly be English (0).
	g.menu = snapshot{profile: g.Input.Layout(w)}
	g.nextCheck = time.Time{}
}

func (g *Guard) released(now time.Time) {
	c := g.change
	if c != nil && c.restoreDeadline.IsZero() {
		c.restoreDeadline = now.Add(restoreTimeout)
		c.warned = false
		g.nextCheck = time.Time{}
	}
	if now.Before(g.nextCheck) {
		return
	}
	g.nextCheck = now.Add(checkInterval)
	if c != nil {
		g.restoreStep(now, false)
		if g.change != nil || g.menu.profile != 0 {
			return
		}
	}
	// SDL can detach the input context when a text field loses focus.
	// Sample while it is still available, before gameplay reports mode 0.
	profile := g.Input.Layout(g.window)
	if !IsManagedProfile(profile) {
		g.menu = snapshot{}
		return
	}
	mode, err := g.Input.IMEMode(g.window, profile)
	if err != nil {
		g.nextCheck = now.Add(retryInterval)
		return
	}
	// A non-text SDL screen and English input can both return zero.
	// An isolated zero gives us no evidence that this menu has an IME
	// context. Only carry zero forward after observing that context.
	if mode == 0 && g.menu.profile != profile {
		g.menu = snapshot{}
		return
	}
	if g.menu.profile != profile || g.menu.mode != mode {
		g.log("menu profile=0x%X mode=0x%X", uint32(profile), mode)
	}
	g.menu = snapshot{profile, mode, now}
}

func (g *Guard) update(now time.Time) {
	profile := g.Input.Layout(g.window)
	if profile == 0 {
		g.readyProfile = 0
		return
	}
	if g.change != nil && g.change.english != 0 {
		switch profile {
		case g.change.english:
			g.change.confirmed = true
			g.readyProfile = profile
			return
		case g.change.profile:
			if !g.change.confirmed && now.Sub(g.change.requested) < layoutTimeout {
				return
			}
			if !g.change.confirmed {
				g.log("Minecraft did not activate the US keyboard layout; trying its IME window")
				g.change.english = 0
				g.readAndSuspendMode(now)
				return
			}
			if g.change.modeKnown {
				g.menu = snapshot{profile, g.change.originalMode, now}
			}
		}
		g.change = nil
	}
	if g.change != nil && g.change.profile != profile {
		g.change = nil
	}
	if !IsManagedProfile(profile) {
		g.menu = snapshot{}
		g.readyProfile = profile
		return
	}
	if g.change == nil {
		g.readyProfile = 0
		c := &change{profile: profile}
		g.change = c
		if g.menu.profile == profile && now.Sub(g.menu.at) <= 3*checkInterval {
			c.originalMode, c.modeKnown, c.fromMenu = g.menu.mode, true, true
		}
		g.menu = snapshot{}
		if g.UseLocalLayout && g.Input.LocalLayouts() {
			english := g.Input.USLayout()
			if english != 0 {
				if !c.modeKnown {
					mode, err := g.Input.IMEMode(g.window, profile)
					c.originalMode, c.modeKnown = mode, err == nil
				}
				if err := g.Input.SetLayout(g.window, english); err == nil {
					c.english, c.requested = english, now
					g.nextCheck = now.Add(25 * time.Millisecond)
					g.log("requested US keyboard layout for Minecraft (was 0x%X)", uint32(profile))
					return
				} else {
					g.log("could not switch Minecraft's keyboard layout: %v", err)
				}
			}
		}
	}
	g.readAndSuspendMode(now)
}

func (g *Guard) readAndSuspendMode(now time.Time) {
	c := g.change
	mode, err := g.Input.IMEMode(g.window, c.profile)
	if err != nil {
		g.readyProfile = 0
		if !c.warned {
			g.log("could not read Minecraft's IME mode; will retry: %v", err)
			c.warned = true
		}
		g.nextCheck = now.Add(retryInterval)
		return
	}
	if !c.modeKnown {
		c.originalMode = mode
		c.modeKnown = true
		g.log("gameplay snapshot profile=0x%X mode=0x%X", uint32(c.profile), mode)
	}
	if mode == 0 {
		g.readyProfile = c.profile
		c.tries = 0
		c.warned = false
		return
	}
	g.readyProfile = 0
	if c.tries == 2 {
		if !c.warned {
			g.log("Minecraft's IME still reports composition mode; will retry")
			c.warned = true
		}
		c.tries = 0
		g.nextCheck = now.Add(retryInterval)
		return
	}
	c.tries++
	first := !c.modeTouched
	c.modeTouched = true
	if err := g.Input.SetIMEMode(g.window, c.profile, 0); err != nil {
		if !c.warned {
			g.log("could not set Minecraft's IME to direct input; will retry: %v", err)
			c.warned = true
		}
		g.nextCheck = now.Add(retryInterval)
	} else {
		g.nextCheck = now.Add(25 * time.Millisecond)
		if first {
			g.log("set Minecraft IME to direct input (profile 0x%X, previous mode 0x%X)", uint32(c.profile), mode)
		}
	}
}

func (g *Guard) Restore() {
	if g.change != nil {
		g.restoreStep(time.Now(), true)
	}
	g.change = nil
	g.menu = snapshot{}
	g.readyProfile = 0
	g.seenCapture = false
	g.nextCheck = time.Time{}
}

// Layout changes are posted, and IMEs may acknowledge a write before it
// takes effect. Keep the original snapshot until readback or a short deadline.
// On blur/exit make one best-effort attempt without a background retry loop.
func (g *Guard) restoreStep(now time.Time, final bool) {
	c, w := g.change, g.window
	if !g.Input.Exists(w) {
		g.change = nil
		return
	}
	if !final && !now.Before(c.restoreDeadline) {
		g.log("restore timed out for profile=0x%X saved=0x%X", uint32(c.profile), c.originalMode)
		g.change = nil
		return
	}
	g.nextCheck = now.Add(verifyInterval)
	current := g.Input.Layout(w)
	if current == 0 {
		g.restoreError(now, "layout unavailable")
		return
	}
	if current != c.profile && current != c.english {
		g.log("restore cancelled: profile changed to 0x%X", uint32(current))
		g.change = nil
		return
	}
	if c.english != 0 && (current == c.english || !c.confirmed && !c.layoutPosted) {
		// If a switch is still queued, post the restoration behind it.
		if !c.layoutPosted {
			if err := g.Input.SetLayout(w, c.profile); err != nil {
				g.restoreError(now, err)
				return
			}
			c.layoutPosted = true
			g.log("requested layout restore to 0x%X", uint32(c.profile))
		}
		if !final || g.Input.Layout(w) != c.profile {
			return
		}
	}
	if !c.modeKnown || !c.modeTouched && c.english == 0 && !c.fromMenu {
		g.change = nil
		return
	}
	mode, err := g.Input.IMEMode(w, c.profile)
	if err == nil && mode == c.originalMode {
		g.log("restore confirmed profile=0x%X mode=0x%X", uint32(c.profile), mode)
		g.menu = snapshot{c.profile, mode, now}
		g.change = nil
		return
	}
	if err != nil && !final {
		g.restoreError(now, err)
		return
	}
	if c.restoreWrites >= 3 && !final {
		g.log("restore unconfirmed profile=0x%X mode=0x%X wanted=0x%X", uint32(c.profile), mode, c.originalMode)
		g.change = nil
		return
	}
	c.restoreWrites++
	if err := g.Input.SetIMEMode(w, c.profile, c.originalMode); err != nil {
		g.restoreError(now, err)
		return
	}
	g.log("requested mode restore profile=0x%X mode=0x%X attempt=%d", uint32(c.profile), c.originalMode, c.restoreWrites)
}

func (g *Guard) restoreError(now time.Time, err any) {
	if !g.change.warned {
		g.log("could not restore Minecraft's input state: %v", err)
		g.change.warned = true
	}
	g.nextCheck = now.Add(checkInterval)
}

func (g *Guard) log(format string, args ...any) {
	if g.Report != nil {
		g.Report(format, args...)
	}
}

func (g *Guard) ReadyProfile() uintptr { return g.readyProfile }

func IsManagedProfile(profile uintptr) bool {
	switch profile & 0x03FF {
	case 0x04, 0x11, 0x12: // Chinese, Japanese, Korean
		return true
	default:
		return false
	}
}
