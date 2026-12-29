# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.1] - 2026-12-30

### Added

- Keep a local diagnostic log by default, with up to two 1 MiB files. Use `-log -` to write only to stderr.
- Set `inventoryKey` to keep direct input when Minecraft releases the mouse within 400 ms of pressing the inventory key. The default (`0`) disables this option.

### Fixed

- Keep Shift and movement keys together while the guard checks the IME. Recheck the input mode after Shift is released.
- Prevent Right Shift taps from triggering unbound actions and send Shift+Space directly to Minecraft 26.3 during gameplay. This SDL workaround applies to Chinese, Japanese and Korean input profiles. Set `sdlShiftFix` to `false` to disable it.
- Preserve the menu input mode across quick transitions between menus and gameplay. Verify IME and keyboard layout restoration for up to 750 ms and respect manual Shift toggles in menus.

## [0.1.0] - 2026-11-12

### Added

- Temporarily switch to direct input while Minecraft Java Edition captures the mouse, and restore the previous input state when the mouse is released or the game loses focus.
- Block configurable shortcuts while Minecraft is in the foreground. By default, block the Windows emoji picker shortcut.
- Recognize SDL3, GLFW, and LWJGL 2 game windows and support Microsoft Pinyin, Microsoft Japanese IME, and Windows per-window keyboard layouts.
- Show the app version in the notification area’s About dialog and in Windows executable properties.
- Publish portable Windows downloads for x64 and ARM64 with an example configuration.

[Unreleased]: https://github.com/billstark001/minecraft-input-guard/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/billstark001/minecraft-input-guard/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/billstark001/minecraft-input-guard/releases/tag/v0.1.0
