# Minecraft Input Guard

A Windows tray utility for Minecraft Java Edition. It temporarily puts the game's input method into direct input while Minecraft captures the mouse, and blocks selected shortcuts while a Minecraft game window is in the foreground. It runs as a separate process and uses the game's Windows window and cursor state.

## Run

Download the ZIP for your Windows architecture (x64 or ARM64) from [GitHub Releases](https://github.com/billstark001/minecraft-input-guard/releases/latest), extract it, and open `MinecraftInputGuard.exe`. If you built from source, open `bin/MinecraftInputGuard.exe`.

Right-click **Minecraft Input Guard** in the notification area and select **About** to see the version or **Exit** to stop it. Click outside the menu or press Escape to dismiss it. Close any earlier standalone emoji-shortcut blocker before running this utility.

The default shortcut is `Win + .`. Some keyboards emit this chord for `Fn + Space`, so both trigger the same rule in Minecraft. Plain Space, a bare Win key, and the chord in other applications pass through normally.

While you control the camera, the utility detects the captured cursor. During the transition into gameplay, unmodified text-producing keys wait until the game input state is confirmed. The utility then replays the presses to the same captured game window. Shift combinations bypass this delay so that movement stays paired with the held modifier. Opening chat or another screen that releases the mouse normally restores the previous input state. The utility also attempts to restore input on focus loss or normal exit. The window filter recognizes SDL3, GLFW, and LWJGL 2 Minecraft windows when they run under `javaw.exe` or `java.exe` with a Minecraft title.

### Input methods

- In Windows' session-wide input mode, Microsoft Pinyin switches temporarily to half-width direct input, and Microsoft Japanese IME switches temporarily to its closed/direct mode. The active input profile stays selected. The utility samples the previous conversion or open state while the menu is still active. It checks restoration against the same window and profile, retrying for up to 750 ms. A manual Shift toggle in a menu takes priority over mode retries.
- If Windows already has **Let me use a different input method for each app window** enabled and the US keyboard layout is installed, the default is to switch Minecraft to that layout temporarily. This keeps IME shortcuts out of gameplay altogether. Set `useLocalLayout` to `false` to prefer direct mode instead. The utility never enables the Windows setting itself.
- Cursor capture is an approximation of gameplay state. A GUI that keeps the mouse captured can continue to use direct input. Legacy Minecraft clients also need their own working support for receiving committed IME text.

## Configure

Copy `config.example.json` to `config.json` beside the executable, then edit it and restart the utility. To keep the file elsewhere, pass `-config <path>`.

```json
{
  "ime": true,
  "useLocalLayout": true,
  "sdlShiftFix": true,
  "inventoryKey": 0,
  "blocked": [
    { "virtualKey": 190, "modifiers": ["Win"] }
  ]
}
```

`virtualKey` is a decimal [Windows virtual-key code](https://learn.microsoft.com/en-us/windows/win32/inputdev/virtual-key-codes). The recognized modifiers are `Win`, `Ctrl`, `Alt`, and `Shift`. Rules match the exact modifier set. Set `blocked` to `[]` to disable shortcut filtering, or set `ime` to `false` to disable input-method management.

### Minecraft 26.3 and Shift

With some East Asian input methods, Minecraft 26.3 can interpret Right Shift as the unbound key, triggering actions such as Xaero's server settings. Mojang lists the unbound-key fix in [MC-311424](https://bugs.mojang.com/browse/MC/issues/MC-311424) for 26.4 Snapshot 2. [SDL's scan code table](https://github.com/libsdl-org/SDL/blob/main/src/events/scancodes_windows.h) also maps the extended scan code to Right Shift.

With `ime` and `sdlShiftFix` enabled, the guard posts a standard right-side Shift scan code and handles Shift+Space directly in the captured 26.3 SDL window when a Chinese, Japanese or Korean profile is active. Left Shift and ordinary movement keys remain native. The workaround skips combinations with Ctrl, Alt or Win already down. It leaves chat, English layouts and other versions alone.

The workaround preserves Right Shift taps. [SDL checks Windows' physical Shift state](https://github.com/libsdl-org/SDL/blob/release-3.4.14/src/video/windows/SDL_windowsevents.c#L2444-L2454) and may release a posted Right Shift early. Use Left Shift for sustained movement. Set `sdlShiftFix` to `false` if a mod already handles this issue or the game uses raw keyboard input.

### Optional inventory detection

Set `inventoryKey` to `69` for E, or use the virtual-key code for your inventory binding. The default `0` disables this heuristic. If Minecraft releases the mouse within 400 ms of that press, the guard leaves the gameplay input state in place and pauses enforcement until the mouse is captured again or the game loses focus. Other screens still restore normally.

The guard cannot see the focused widget inside Minecraft. A different screen opened in that interval can look like an inventory, and a slow inventory can miss the interval. Recipe and mod search boxes may need a manual input switch. Set this option back to `0` if you prefer automatic restoration in those screens.

## Build and test

Use Go 1.24 or newer on Windows. The recommended toolchain is set in `go.mod`. Run these targets with GNU Make, or with `mingw32-make` if that is its executable name on your system.

| Command | Action |
| --- | --- |
| `make fmt` | Format Go source |
| `make vet` | Run static checks |
| `make test` | Run unit tests |
| `make check` | Run static checks and tests |
| `make build` | Build the tray executable in `bin/` |
| `make resources` | Regenerate the embedded Windows icon and version information |
| `make all` | Run checks and build |
| `make run` | Run from source with console diagnostics |
| `make observe` | Observe Minecraft focus, cursor state, and layout without changing input |
| `make clean` | Remove the built executable |

## Diagnostics

Normal runs append to `%LOCALAPPDATA%\MinecraftInputGuard\guard.log`. The file rotates at 1 MiB and retains one backup, `guard.log.1`. Use `-log <path>` for a different dedicated file. Its `.1` sibling is reserved for rotation, and the first rollover trims older oversized logs to the most recent 1 MiB. Use `-log -` for stderr only. Observation mode defaults to stderr. An unavailable default log directory does not prevent the guard from running.

For a bug report, include the approximate local time, the game and IME versions, and the relevant entries from both files. The log includes mouse transitions, profile and mode values, restoration attempts, and aggregate counts of delayed, replayed, discarded and redirected events. It omits individual keys, typed text and Minecraft window titles.

## Release

Set the new `major.minor.patch` version in `internal/version/VERSION`, add a matching dated section to [CHANGELOG.md](CHANGELOG.md), and run `make resources`. Commit both generated Windows resource files with the change.

CI runs static checks and tests on Windows and uploads the same x64 and ARM64 ZIPs used for release. After the version change is on `main` and CI passes, run the **Release** workflow on `main`. It repeats the checks and publishes the version tag, ZIPs, and notes from the changelog.
