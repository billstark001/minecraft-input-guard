package game

import (
	"testing"
	"time"
)

func TestInventoryHintScopedAndConsumed(t *testing.T) {
	w := Window{Handle: 1, PID: 2, Thread: 3}
	now := time.Now()
	h := &InventoryHint{Window: w, At: now}
	var i Inventory
	for n, tc := range []struct {
		mode MouseMode
		hint *InventoryHint
		want MouseMode
	}{
		{MouseCaptured, h, MouseCaptured},
		{MouseUnknown, nil, MouseUnknown},
		{MouseReleased, nil, MouseInventory},
		{MouseReleased, nil, MouseInventory},
		{MouseCaptured, nil, MouseCaptured},
		{MouseReleased, nil, MouseReleased},
	} {
		if got := i.Observe(w, tc.mode, tc.hint, now.Add(time.Duration(n)*100*time.Millisecond)); got != tc.want {
			t.Errorf("step %d got %s, want %s", n, got, tc.want)
		}
	}
	if i.Observe(w, MouseReleased, h, now.Add(time.Second)) != MouseReleased {
		t.Fatal("stale hint")
	}
	if i.Observe(w, MouseReleased, h, now) != MouseInventory {
		t.Fatal("missed a fast inventory open")
	}
	i.Observe(Window{}, MouseUnknown, nil, now)
	if i.Observe(w, MouseReleased, nil, now) != MouseReleased {
		t.Fatal("inventory persisted across blur")
	}
	w.PID++
	if i.Observe(w, MouseReleased, h, now) != MouseReleased {
		t.Fatal("reused handle inherited hint")
	}
}
