package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"minecraft-input-guard/internal/config"
	"minecraft-input-guard/internal/diagnostic"
	"minecraft-input-guard/internal/game"
	"minecraft-input-guard/internal/hotkey"
	"minecraft-input-guard/internal/ime"
	"minecraft-input-guard/internal/version"
	"minecraft-input-guard/internal/win32"
)

const sampleInterval = 25 * time.Millisecond

func main() {
	var configPath, logPath string
	var observe, showVersion bool
	flag.StringVar(&configPath, "config", "", "path to JSON configuration (default: config.json beside the executable)")
	flag.StringVar(&logPath, "log", "", "rotating diagnostics file (default: local app data, - for stderr only)")
	flag.BoolVar(&observe, "observe", false, "report mouse and input state without changing input")
	flag.BoolVar(&showVersion, "version", false, "print the application version and exit")
	flag.Parse()

	if showVersion {
		fmt.Println(version.Number())
		return
	}

	logger := log.New(os.Stderr, "", log.Ldate|log.Ltime|log.Lmicroseconds)
	if logPath != "-" && (logPath != "" || !observe) {
		explicit := logPath != ""
		var err error
		var file *diagnostic.File
		if !explicit {
			logPath, err = diagnostic.DefaultPath()
		}
		if err == nil {
			file, err = diagnostic.Open(logPath)
		}
		if err != nil && explicit {
			win32.ShowError(err)
			return
		}
		if err != nil {
			logger.Printf("diagnostic file unavailable: %v", err)
		} else {
			defer file.Close()
			logger.SetOutput(io.MultiWriter(file, os.Stderr))
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if observe {
		observeOnly(ctx, logger)
		return
	}
	optional := configPath == ""
	if optional {
		executable, err := os.Executable()
		if err != nil {
			win32.ShowError(err)
			return
		}
		configPath = filepath.Join(filepath.Dir(executable), "config.json")
	}
	options, err := config.Load(configPath, optional)
	if err == nil {
		err = run(ctx, options, logger)
	}
	if err != nil {
		logger.Print(err)
		win32.ShowError(err)
	}
}

func run(ctx context.Context, options config.Options, logger *log.Logger) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	release, first, err := win32.AcquireInstance()
	if err != nil {
		return err
	}
	if !first {
		logger.Print("Minecraft Input Guard is already running")
		return nil
	}
	defer release()

	desktop, err := win32.NewDesktop()
	if err != nil {
		return err
	}
	keys := &keyboard{
		shortcuts:     hotkey.New(options.Blocked, win32.KeyDown),
		ime:           options.IME,
		notify:        desktop.NotifyInputState,
		shiftFix:      options.SDLShiftFix,
		redirect:      hotkey.NewSDLRedirect(win32.KeyDown),
		inventoryKey:  options.InventoryKey,
		inventoryDown: options.InventoryKey != 0 && win32.KeyDown(options.InventoryKey),
	}
	desktop.OnInputStateChange = keys.flush
	if len(options.Blocked) != 0 || options.IME {
		removeHook, err := win32.InstallKeyboardHook(keys.event)
		if err != nil {
			desktop.Close()
			_ = desktop.Run()
			return err
		}
		defer removeHook()
		defer keys.redirect.Release(keys.postSDL)
	}

	input := win32.Input{}
	logger.Printf("running v%s ime=%t localLayouts=%t preferLocal=%t sdlShiftFix=%t inventoryHint=%t blocked=%d",
		version.Number(), options.IME, input.LocalLayouts(), options.UseLocalLayout,
		options.SDLShiftFix, options.InventoryKey != 0, len(options.Blocked))
	defer logger.Print("stopped")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if options.IME {
			monitor(ctx, &ime.Guard{
				Input: input, UseLocalLayout: options.UseLocalLayout, Report: logger.Printf,
			}, keys)
		}
	}()
	go func() {
		<-ctx.Done()
		desktop.Close()
	}()
	err = desktop.Run()
	cancel()
	<-done
	return err
}

type sampler struct {
	cursor win32.CursorDetector
	last   uintptr
	window game.Window
	until  time.Time
}

func (s *sampler) read(now time.Time) (game.Window, game.MouseMode) {
	hwnd := win32.Foreground()
	if hwnd != s.last || !now.Before(s.until) {
		s.last = hwnd
		s.window = win32.MinecraftWindow(hwnd)
		s.until = now.Add(time.Second)
	}
	if s.window.Handle == 0 {
		return s.window, game.MouseUnknown
	}
	return s.window, s.cursor.Mode()
}

func monitor(ctx context.Context, guard *ime.Guard, keys *keyboard) {
	defer guard.Restore()
	defer keys.stats.report(guard.Report)
	tick := time.NewTicker(sampleInterval)
	defer tick.Stop()
	var state sampler
	var previous inputState
	var inventory game.Inventory
	var lastReport time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			window, mode := state.read(now)
			mode = inventory.Observe(window, mode, keys.inventory.Swap(nil), now)
			if manual := keys.menuSwitch.Swap(nil); manual != nil && *manual == window && mode == game.MouseReleased {
				guard.MenuSwitch(window)
			}
			revision := keys.revision.Load()
			if revision != previous.revision {
				guard.Recheck()
			}
			guard.Observe(window, mode, now)
			snapshot := inputState{window: window, mode: mode, readyProfile: guard.ReadyProfile(), revision: revision}
			if snapshot != previous {
				if window != previous.window || mode != previous.mode || snapshot.readyProfile != previous.readyProfile {
					guard.Report("foreground=%t mouse=%s ready=0x%X", window.Handle != 0, mode, uint32(snapshot.readyProfile))
				}
				previous = snapshot
				keys.state.Store(&snapshot)
				keys.notify()
			}
			if now.Sub(lastReport) >= 5*time.Second {
				keys.stats.report(guard.Report)
				lastReport = now
			}
		}
	}
}

func observeOnly(ctx context.Context, logger *log.Logger) {
	input := win32.Input{}
	logger.Printf("Windows per-window layouts: %t; US keyboard layout: 0x%X", input.LocalLayouts(), uint32(input.USLayout()))
	logger.Print("read-only observation; Ctrl+C to stop")
	tick := time.NewTicker(sampleInterval)
	defer tick.Stop()
	var state sampler
	var last string
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			window, mode := state.read(now)
			status := "Minecraft is not in the foreground"
			if window.Handle != 0 {
				clip, _ := win32.CursorClip()
				status = fmt.Sprintf("Minecraft HWND 0x%X, mouse %s, layout 0x%X, SDL 26.3 %t, clip %v",
					window.Handle, mode, uint32(input.Layout(window)), win32.NeedsShiftFix(window), clip)
			}
			if last != status {
				logger.Print(status)
				last = status
			}
		}
	}
}
