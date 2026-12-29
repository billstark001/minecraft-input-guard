package game

import (
	"strings"
)

type Window struct {
	Handle uintptr
	Thread uint32
	PID    uint32
}

func Match(class, title, executable string) bool {
	switch class {
	case "SDL_app", "GLFW30", "LWJGL":
	default:
		return false
	}
	if title != "Minecraft" && !strings.HasPrefix(title, "Minecraft ") && !strings.HasPrefix(title, "Minecraft*") {
		return false
	}
	return strings.EqualFold(executable, "javaw.exe") || strings.EqualFold(executable, "java.exe")
}

// Affected SDL builds report an extended Right Shift as the unbound key
// (MC-311424). Leave newer versions and non-SDL clients alone.
func NeedsShiftFix(class, title string) bool {
	if class != "SDL_app" {
		return false
	}
	rest, ok := strings.CutPrefix(title, "Minecraft")
	if !ok {
		return false
	}
	rest, ok = strings.CutPrefix(strings.TrimPrefix(rest, "*"), " 26.3")
	return ok && (rest == "" || strings.ContainsRune(" *.-", rune(rest[0])))
}
