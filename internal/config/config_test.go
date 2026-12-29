package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompatibilityOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	options, err := Load(path, true)
	if err != nil || !options.SDLShiftFix || options.InventoryKey != 0 || !options.UseLocalLayout {
		t.Fatalf("defaults: %+v %v", options, err)
	}
	if err := os.WriteFile(path, []byte(`{"inventoryKey":69,"sdlShiftFix":false,"useLocalLayout":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	options, err = Load(path, false)
	if err != nil || options.SDLShiftFix || options.InventoryKey != 'E' || options.UseLocalLayout || !options.IME {
		t.Fatalf("configured: %+v %v", options, err)
	}
	for _, invalid := range []uint8{1, 0x10, 0xA1, 0xFF} {
		if _, err := compile(fileOptions{InventoryKey: invalid}); err == nil {
			t.Errorf("accepted inventory key %#x", invalid)
		}
	}
}
