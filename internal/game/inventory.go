package game

import "time"

// An inventory hint is one delivered inventory binding, never a history of
// keys. Only the first cursor release in this window can consume it.
type InventoryHint struct {
	Window Window
	At     time.Time
}

type Inventory struct {
	hint InventoryHint
	open Window
}

func (i *Inventory) Observe(w Window, mode MouseMode, hint *InventoryHint, now time.Time) MouseMode {
	if w.Handle == 0 || i.open != w {
		i.open = Window{}
	}
	if hint != nil {
		i.hint = *hint
	}
	if w.Handle == 0 || i.hint.Window != w || now.Sub(i.hint.At) > 400*time.Millisecond {
		i.hint = InventoryHint{}
	}
	switch mode {
	case MouseCaptured:
		i.open = Window{}
	case MouseReleased:
		if i.hint.Window.Handle != 0 {
			i.open = w
			i.hint = InventoryHint{}
		}
		if i.open.Handle != 0 {
			return MouseInventory
		}
	}
	return mode
}
