package game

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		class, title, executable string
		want                     bool
	}{
		{"SDL_app", "Minecraft* 26.3 - 单人游戏", "javaw.exe", true},
		{"GLFW30", "Minecraft 1.16.5", "Javaw.EXE", true},
		{"LWJGL", "Minecraft 1.7.10", "java.exe", true},
		{"GLFW30", "Minecraft Launcher", "MinecraftLauncher.exe", false},
		{"Qt6112QWindowIcon", "Prism Launcher", "prismlauncher.exe", false},
		{"GLFW30", "Another Game", "javaw.exe", false},
	}
	for _, c := range cases {
		if got := Match(c.class, c.title, c.executable); got != c.want {
			t.Errorf("Match(%q, %q, %q) = %t, want %t", c.class, c.title, c.executable, got, c.want)
		}
	}
}

func TestNeedsShiftFix(t *testing.T) {
	for _, tc := range []struct {
		class, title string
		want         bool
	}{
		{"SDL_app", "Minecraft* 26.3 - 单人游戏", true},
		{"SDL_app", "Minecraft 26.3", true},
		{"SDL_app", "Minecraft 26.3.1", true},
		{"SDL_app", "Minecraft* 26.4", false},
		{"SDL_app", "Minecraft 26.30", false},
		{"SDL_app", "Minecraft", false},
		{"GLFW30", "Minecraft 26.3", false},
		{"SDL_app", "Other game 26.3", false},
	} {
		if NeedsShiftFix(tc.class, tc.title) != tc.want {
			t.Errorf("unexpected matching for %+v", tc)
		}
	}
}
