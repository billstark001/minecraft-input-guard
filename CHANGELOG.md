# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Keep a rotating local diagnostic log with up to two 1 MiB files.
- Optionally keep direct input when opening inventory with a configured key.

### Fixed

- Work around Minecraft 26.3 treating Right Shift as an unbound key with some IMEs. Keep Shift movement combinations together and handle Shift+Space in the affected SDL window.
- Preserve recent menu input modes through quick transitions, verify IME and layout restoration, and stop retrying when the user changes the input mode.

## [0.1.0] - 2026-11-12

### Added

- Temporarily switch to direct input while Minecraft Java Edition captures the mouse, and restore the previous input state when the mouse is released or the game loses focus.
- Block configurable shortcuts while Minecraft is in the foreground. By default, block the Windows emoji picker shortcut.
- Recognize SDL3, GLFW, and LWJGL 2 game windows and support Microsoft Pinyin, Microsoft Japanese IME, and Windows per-window keyboard layouts.
- Show the app version in the notification area’s About dialog and in Windows executable properties.
- Publish portable Windows downloads for x64 and ARM64 with an example configuration.

[Unreleased]: https://github.com/billstark001/minecraft-input-guard/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/billstark001/minecraft-input-guard/releases/tag/v0.1.0
