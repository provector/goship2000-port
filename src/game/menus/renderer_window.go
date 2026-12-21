//go:build !headless

package menus

import (
	"encoding/json"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	assetdata "gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/diagnostics"
	"gunship2000-assets/game/nativeaudio"
	sound "gunship2000-assets/game/sounds"
	"gunship2000-assets/internal/branding"
	"gunship2000-assets/internal/presentationstats"
	"gunship2000-assets/internal/rasterlayout"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// raylib's desktop GLFW backend forwards the extended keycodes unchanged.
const keyF13 int32 = 302

func RunOfficeWindow(o *Office, options WindowOptions) error {
	if options.FrontEnd != nil {
		defer options.FrontEnd.AbandonFilmRecording()
		defer options.FrontEnd.finishPendingRejectionWrite()
	}
	options.Runtime = options.Runtime.Effective()
	if err := options.Runtime.Validate(); err != nil {
		return fmt.Errorf("runtime configuration: %w", err)
	}
	if options.FrontEnd != nil {
		options.FrontEnd.Runtime = options.Runtime
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if branding.DeveloperTools && options.CaptureDirectory != "" {
		directory, err := assetdata.GeneratedPath(options.CaptureDirectory, o.Assets.Root)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(directory), 0755); err != nil {
			return err
		}
		if err = os.Mkdir(directory, 0755); err != nil {
			return err
		}
		options.CaptureDirectory = directory
	}
	level := rl.LogWarning
	if branding.DeveloperTools && options.Development && options.SceneSmoke {
		level = rl.LogInfo
	}
	rl.SetTraceLogLevel(level)
	// Opt-in experiment acceptance route. Use the actual loaded document,
	// context and scene, then exit before opening input and sound devices.
	probe := os.Getenv("GOSHIP2000_GL_PROBE") == "1" && os.Getenv("GOSHIP2000_DATA_DIR") != ""
	if probe {
		rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowUnfocused)
	} else {
		rl.SetConfigFlags(rl.FlagWindowResizable)
	}
	if branding.DeveloperTools && options.Development {
		// The controller, career and replay owners keep their disposable stores.
		if os.Getenv("GOSHIP2000_TRIAL_PERSIST") == "1" {
			scratch := filepath.Dir(options.AppDirectory)
			if (filepath.Base(scratch) == "tmp" || filepath.Base(scratch) == ".sessions") && filepath.Base(filepath.Dir(scratch)) == "manual-test" {
				options.graphicsStore = filepath.Join(filepath.Dir(scratch), "store")
			}
		}
		if effect := os.Getenv("GOSHIP2000_TRIAL_WEATHER"); effect != "" {
			w := options.GPU.Weather.Normalized()
			w.Force = effect
			if w.Mode == "Original" {
				w.Mode = "Enhanced"
			}
			options.GPU.Weather = w.Normalized()
		}
	}
	requestAdapter(options.GPU)
	preferPositionableGameWindow()
	rl.InitWindow(int32(options.Width), int32(options.Height), "goship2000")
	if !rl.IsWindowReady() {
		if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
			return fmt.Errorf("could not open the game graphics window. The Linux ARM64 package needs an active X11 or XWayland display and a working EGL/OpenGL ES driver")
		}
		return fmt.Errorf("raylib could not create a window / graphics context")
	}
	defer rl.CloseWindow()
	var world worldDisplay
	world.start(options.GPU)
	defer world.close()
	if probe {
		if !rl.IsWindowHidden() || rl.IsWindowFocused() {
			return fmt.Errorf("graphics probe requires an unfocused hidden window")
		}
		if options.FrontEnd != nil {
			fmt.Println(MainWindowTitle)
			fmt.Printf("GL5h profiles=%+v savedir=%s\n", options.FrontEnd.Atmosphere.Independent(), options.graphicsStore)
		}
		fmt.Printf("GL5 game store=%s rendering=%s graphics=%+v resolution=%s fps=%d meter=%t\n", options.AppDirectory, options.GPU.Renderer(options.Runtime), options.GPU, options.Runtime.SimulationResolution, options.Runtime.PresentationFPS, options.DrawFPSCPU)
		if options.GPU.OpenGL && world.device == nil {
			return fmt.Errorf("OpenGL initialisation failed")
		}
		if flightScene(options.FrontEnd) {
			tex, e := world.frame(options.FrontEnd, options.GPU)
			if e != nil {
				return e
			}
			fmt.Printf("GL5 active=%s texture=%dx%d actors=%+v\n", activeRenderer(options.FrontEnd, tex.ID != 0), tex.Width, tex.Height, world.last)
			fmt.Printf("GL5h visibility=%v weather=%+v particles=%d\n", options.FrontEnd.Rendering.glVisibility(options.GPU.Weather.Normalized().Mode), options.GPU.Weather.Normalized(), world.mainPass.Particles)
		}
		return nil
	}
	releaseExport := bindScreenshotOutput(options.SavesDirectory)
	defer releaseExport()
	shots := windowScreenshots{saves: options.SavesDirectory, level: level}
	defer shots.close()
	if options.FrontEnd != nil && options.FrontEnd.Startup != nil {
		defer options.FrontEnd.releaseStartup()
	}
	rl.SetWindowTitle(MainWindowTitle)
	branding.SetGameIcon()
	graphics := graphicsWindow{surfacePreview: surfaceStart(options.Port, options.GroundExperiment || branding.DeveloperTools || options.Port.GraphicsMemory.Selected != "original"), desktop: openDesktopFullscreen(), nativeWayland: nativeWaylandGameWindow()}
	defer graphics.desktop.close()
	defer func() {
		if err := graphics.flush(options, true); err != nil {
			fmt.Println(err)
		}
	}()
	graphics.recoverStartup()
	initial := graphics.currentWindow()
	initial.mode = options.WindowMode
	if options.GPU.OpenGL && initial.mode == configuration.Windowed {
		initial = fitExtendedWindow(initial)
	}
	graphics.setDisplayWindow(initial)
	defer rl.EnableCursor()
	if options.FrontEnd != nil {
		rl.SetExitKey(rl.KeyNull)
	}
	rl.SetWindowMinSize(320, 200)
	lastFPS := options.Runtime.PresentationFPS
	rl.SetTargetFPS(int32(lastFPS))
	synced := rl.IsWindowState(rl.FlagVsyncHint)
	meter := presentationstats.Start(options.DrawFPSCPU)
	gamepad := openGameController(options.AppDirectory)
	gamepad.pointerSpeed = options.ControllerPointerSpeed
	gamepad.swapYawRoll = options.Runtime.SwapYawRollAxis
	defer gamepad.Close()
	capture := mouseCapture{}
	latch := windowInput{}
	var gpsKeys [2]gpsArrow
	if options.BrandSplash && options.FrontEnd != nil && options.FrontEnd.Screen == ScreenStartup {
		closed, err := presentBrand(options, &shots, gamepad, &latch, &capture, meter)
		if closed || err != nil {
			return err
		}
	}
	var audio *sound.AudioPlayer
	if options.FrontEnd != nil && o.Assets.Audio != nil {
		prefs := sound.DefaultAudioPreferences()
		if options.AudioPreferences != nil {
			prefs = *options.AudioPreferences
		}
		var audioErr error
		audio, audioErr = sound.NewAudioPlayer(o.Assets.Audio, prefs)
		if audioErr != nil {
			return audioErr
		}
		if options.SoundEffectsEnabled != nil {
			audio.SetSoundEffectsEnabled(*options.SoundEffectsEnabled)
		}
		if options.MusicEnabled != nil {
			audio.SetMusicEnabled(*options.MusicEnabled)
		}
		syncFrontEndAudio(audio, options.FrontEnd)
		if options.FrontEnd.Startup != nil {
			options.FrontEnd.Startup.AudioBusy = func(stage int) bool { return stage == 1 && audio.MusicBusy() }
		}
		closeAudio := sound.StartAudioOutput(audio, nativeaudio.OpenAudioOutput, os.Stderr)
		defer closeAudio()
		if diagnostics.Enabled(slog.LevelDebug) {
			diagnostics.Debug("audio", "Audio output opened", "state", audio.Status())
		}
		if branding.DeveloperTools && options.Development && !options.SceneSmoke && options.FrontEnd.Screen == ScreenScene && options.FrontEnd.Rendering != nil && options.FrontEnd.Rendering.Flight != nil {
			// Direct development entry bypasses the MFD loader. Supply its explicit
			// late0bh(1) boundary once; normal preflight uses the real readiness latch.
			audio.PlayInitializationStart()
		}
	}
	rgba, err := assetdata.FrameRGBA(o.Frame(options.DrawPointer), o.Assets.Palette)
	if options.FrontEnd != nil && !(world.device != nil && options.GPU.OpenGL && flightScene(options.FrontEnd)) {
		rgba, err = options.FrontEnd.RenderRGBA(options.DrawPointer)
	}
	if err != nil {
		return err
	}
	// NewImage references Go-owned bytes. Loading copies them to the GPU; calling
	// UnloadImage here would incorrectly free Go memory through the C allocator.
	texture := rl.LoadTextureFromImage(rl.NewImage(rgba.Pix, int32(rgba.Rect.Dx()), int32(rgba.Rect.Dy()), 1, rl.UncompressedR8g8b8a8))
	if texture.ID == 0 {
		return fmt.Errorf("raylib could not upload office texture")
	}
	// Keep the opening target during Alt+O so cancellation needs no allocation.
	var opening rl.Texture2D
	defer func() {
		rl.UnloadTexture(texture)
		if opening.ID != 0 {
			rl.UnloadTexture(opening)
		}
	}()
	rl.SetTextureFilter(texture, rl.FilterPoint)
	clock := tickAccumulator{Rate: options.TickRate}
	paused := false
	hidden := false
	type smokeCheckpoint struct {
		Frame          int      `json:"frame"`
		Window         [2]int   `json:"window"`
		Viewport       Viewport `json:"viewport"`
		LogicalPointer [2]int   `json:"logical_pointer"`
		HoverKey       int      `json:"hover_key"`
		Ticks          uint64   `json:"ticks"`
		CursorHidden   bool     `json:"host_cursor_hidden"`
		Focused        bool     `json:"focused"`
		SmokePointer   bool     `json:"programmatic_smoke_pointer"`
		Screen         Screen   `json:"screen"`
		StartupStage   int      `json:"startup_stage"`
		StartupFrame   int      `json:"startup_frame"`
	}
	var checkpoints []smokeCheckpoint
	var flightTriggerWitnesses []map[string]any
	lastFlightTrigger := false
	var pointerWitnesses []map[string]any

	var utilityKeys utilityKeyChords
	var inputClock flightWindowClock
	heldKeys := map[int32]bool{}
	responseKeys := map[int32]bool{}
	menuTest := menuSmokeSequence{}
	briefingTest := briefingSmokeSequence{}
	preflightTest := preflightSmokeSequence{}
	sceneTest := renderingSmokeSequence{}
	var sceneTimings []sceneFrameTiming
	var audioBoundaries []map[string]any
	lastAudioBoundary := ""
	capturedScreens := map[string]bool{}
	probeKey := ""
	probeSequence := 0
	lastScreenKey, stableScreenFrames := "", 0
	shortcuts := windowShortcuts{}
	var point pointWindow
	var crashInputRelease bool
	var crashClockSuspended bool

	keyMakes := make([]int32, 0, 16)
	logNotice := ""
	noticeInk := rl.White
	logNoticeUntil := time.Time{}
	if world.failed {
		logNotice = "OpenGL unavailable. Using software."
		logNoticeUntil = time.Now().Add(6 * time.Second)
	}
	var lastRain float32
	dryAudio := options.Development && os.Getenv("GOSHIP2000_DRY_AUDIO") == "1"
	for frame := 0; ; frame++ {
		// The active flight backend may have changed during a replay.
		if c := options.FrontEnd; c != nil && isMissionScreen(c.Screen) {
			glFlight := world.device != nil && options.GPU.OpenGL
			c.combinedForecast = glFlight && !options.GPU.Legacy && (options.GPU.Weather.Mode == "Combined" || options.GPU.Weather.Mode == "Enhanced")
			if c.Mission != nil && c.Mission.View != nil {
				c.Mission.View.intel.software = !glFlight
			}
		}
		if err := graphics.flush(options, false); err != nil {
			logNotice, noticeInk, logNoticeUntil = err.Error(), rl.White, time.Now().Add(6*time.Second)
		}
		elapsed := float64(rl.GetFrameTime())
		for key := range graphics.consumed {
			if !rl.IsKeyDown(key) {
				delete(graphics.consumed, key)
			}
		}
		keyMakes = keyMakes[:0]
		f11Makes, altMake := 0, false
		screenshotCount := 0
		for key := rl.GetKeyPressed(); key != 0; key = rl.GetKeyPressed() {
			if (key == keyF13 || key == keyF13+1) && gamepad.live != nil && gamepad.live.UsesKeyboardModifier(int(key-keyF13)) {
				continue
			} // GLFW F13/F14 are controller modifiers.
			if graphics.consumed[key] {
				continue
			}
			switch key {
			case rl.KeyF11:
				f11Makes++
				continue
			case rl.KeyF12:
				screenshotCount++
				continue
			}
			keyMakes = append(keyMakes, key)
			altMake = altMake || key == rl.KeyLeftAlt || key == rl.KeyRightAlt
		}
		altHeld := graphics.keyDown(rl.KeyLeftAlt) || graphics.keyDown(rl.KeyRightAlt)
		allowed := !point.open && !point.fadeIn && graphics.menu == nil && rl.IsWindowFocused()
		otherModifier := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) || rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl) || rl.IsKeyDown(rl.KeyLeftSuper) || rl.IsKeyDown(rl.KeyRightSuper)
		// The target of an unfinished compositor handoff is the logical mode
		// for another shortcut pressed before its acknowledgement.
		mode := graphics.mode
		if graphics.handoff != nil {
			mode = graphics.handoff.mode
		}
		if target, toggle := shortcuts.read(allowed, altHeld || altMake, otherModifier, rl.IsKeyDown(rl.KeyF11), f11Makes, mode); toggle {
			w := graphics.currentWindow()
			w.mode = target
			graphics.setDisplayWindow(w)
		}
		suppressEnter := altHeld || altMake
		if suppressEnter {
			for _, k := range [...]int32{rl.KeyEnter, rl.KeyKpEnter} {
				if rl.IsKeyDown(k) {
					if graphics.consumed == nil {
						graphics.consumed = make(map[int32]bool)
					}
					graphics.consumed[k] = true
				}
			}
		}
		closeRequested := rl.WindowShouldClose()
		keyMakes, pointChord := graphics.takePointShortcut(keyMakes, (altHeld || altMake) && !otherModifier)
		focused := rl.IsWindowFocused() && !rl.IsWindowMinimized()
		pointKeys := keyMakes
		if !focused {
			pointChord, pointKeys = noPointAction, nil
		}
		if gamepad.live != nil {
			var held uint8
			for i := int32(0); i < 2; i++ {
				if rl.IsKeyDown(keyF13 + i) {
					held |= 1 << i
				}
			}
			gamepad.live.KeyboardModifiers = held
		}
		if point.open {
			confirm, cancel := gamepad.pointMenuResponse(focused)
			if cancel {
				pointKeys = append(pointKeys, rl.KeyEscape)
			} else if confirm {
				pointKeys = append(pointKeys, rl.KeyEnter)
			}
		}
		blocked, notice := point.input(options.FrontEnd, pointKeys, pointChord, closeRequested, &graphics)
		if point.restored {
			if engine, p := graphicsScene(options.FrontEnd); p != nil {
				engine.Atmosphere = options.FrontEnd.Atmosphere
				p.atmosphere = engine.Atmosphere
				applyDisplay(options.FrontEnd, options.Runtime)
			}
			point.syncRestoredAudio(audio, options.FrontEnd.Rendering.collectiveRotorPitch())
		}
		if !blocked {
			if graphics.menu != nil {
				keyMakes = graphics.controllerKeys(gamepad, keyMakes, focused)
			}
			if branding.DeveloperTools && options.Development && focused && (graphics.keyDown(rl.KeyLeftControl) || graphics.keyDown(rl.KeyRightControl)) && !altHeld && graphics.menu == nil && !closeRequested && rl.IsKeyPressed(rl.KeyGrave) {
				if _, p := graphicsScene(options.FrontEnd); p != nil {
					if graphics.keyDown(rl.KeyLeftShift) || graphics.keyDown(rl.KeyRightShift) {
						if options.GPU.OpenGL {
							modes := configuration.PatternModes()
							options.GPU.PatternMotion = modes[(options.GPU.PatternIndex()+1)%len(modes)]
							logNotice, noticeInk, logNoticeUntil = "Mem Pattern  "+options.GPU.PatternMotion, rl.White, time.Now().Add(1500*time.Millisecond)
						}
					} else {
						prefs := displayPreferences{options.Runtime, graphics.currentWindow(), options.DrawFPSCPU}
						g := &graphicsOptions{gpu: options.GPU, draft: prefs, original: prefs, dirty: true, row: 1, shortcut: true}
						g.cycle(1)
						applyDisplay(options.FrontEnd, g.draft.runtime)
						graphics.menu = g
						graphics.confirmAfterUpload = true
						blocked = true
					}
				}
			} else {
				blocked, notice = graphics.input(&options, keyMakes, altHeld || altMake, false, closeRequested, &meter)
			}
		}
		inputTime, elapsed := inputClock.frame(elapsed, blocked)
		if blocked {
			for rl.GetCharPressed() != 0 {
			}
		}
		if notice != "" {
			noticeInk = rl.White
			logNotice = notice
			logNoticeUntil = time.Now().Add(6 * time.Second)
		}
		if closeRequested {
			blocked = false
		}
		if options.FrontEnd == nil && closeRequested {
			break
		}
		if options.FrontEnd != nil && options.FrontEnd.ExitRequested {
			break
		}
		if branding.DeveloperTools && options.Development && options.SmokeFrames > 0 {
			if frame == 30 {
				rl.SetWindowSize(1280, 720)
			}
			if frame == 60 {
				rl.SetWindowSize(800, 800)
			}
			if frame >= options.SmokeFrames {
				break
			}
		}
		viewport := officeViewport(int(rl.GetScreenWidth()), int(rl.GetScreenHeight()), options.SquarePixels)
		mouse := rl.GetMousePosition()
		motion := rl.GetMouseDelta() // Exactly one raw backend sample per input update.
		x, y, inside := viewport.LogicalPoint(float64(mouse.X), float64(mouse.Y))
		logicalHeight := 191
		if options.FrontEnd != nil && options.FrontEnd.Screen == ScreenMissionEditor {
			logicalHeight = 200
		}
		active := inside && y < logicalHeight && rl.IsWindowFocused()
		client := mouse.X >= 0 && mouse.Y >= 0 && mouse.X < float32(rl.GetScreenWidth()) && mouse.Y < float32(rl.GetScreenHeight())
		// Disabled-cursor coordinates are virtual and may be outside the client;
		// client membership is needed only for a released acquisition click.
		captureEpoch := "office"
		if options.FrontEnd != nil {
			captureEpoch = string(options.FrontEnd.Screen)
		}
		ctrlHeld := graphics.keyDown(rl.KeyLeftControl) || graphics.keyDown(rl.KeyRightControl)
		pointer := capture.Read(mouseCaptureSample{
			LogicalHeight: logicalHeight, Enabled: options.Runtime.Effective().MouseCapture == "click", Focused: rl.IsWindowFocused(), Minimized: rl.IsWindowMinimized(), Client: client,
			Left: rl.IsMouseButtonDown(rl.MouseButtonLeft), Right: rl.IsMouseButtonDown(rl.MouseButtonRight), CtrlF10: ctrlHeld && graphics.keyDown(rl.KeyF10), F10: graphics.keyDown(rl.KeyF10),
			AbsoluteX: x, AbsoluteY: y, AbsoluteInside: active, DeltaX: float64(motion.X), DeltaY: float64(motion.Y), Viewport: viewport, Epoch: captureEpoch,
		})
		if pointer.Acquire {
			rl.DisableCursor()
		}
		if pointer.Release {
			rl.EnableCursor()
			hidden = false
		}
		x, y, active = pointer.X, pointer.Y, pointer.Inside
		actualPointerActive := active && (pointer.Captured || options.Runtime.Effective().MouseCapture == "disabled")
		if branding.DeveloperTools && options.Development && options.SmokeFrames > 0 && (options.MenuSmoke || options.StartupSmoke || options.BriefingSmoke || options.PreflightSmoke || options.SceneSmoke) {
			// Semantic smoke scenarios own a supplied pointer. A bounded development
			// window without a scenario keeps real OS mouse input for dispatch tests.
			// The smoke path exercises our own logical pointer/viewport, not OS input and
			// never original-game execution. Normal runs always use the real mouse.
			targets := [][2]int{{184, 70}, {140, 88}, {270, 45}}
			p := targets[(frame/30)%len(targets)]
			mx := viewport.X + (float64(p[0])+.5)*viewport.Width/320
			my := viewport.Y + (float64(p[1])+.5)*viewport.Height/200
			x, y, inside = viewport.LogicalPoint(mx, my)
			active = inside && y < logicalHeight
			actualPointerActive = active // Explicit synthetic development pointer only.
		}
		switch {
		case options.FrontEnd != nil && !blocked:
			c := options.FrontEnd
			anyKey := false
			debriefKey := false
			triggerPressed := false
			for _, key := range keyMakes {
				if !windowResponseMake(key, suppressEnter) {
					continue
				}
				debriefKey = debriefKey || debriefResponseKey(key)
				heldKeys[key] = true
				if key == rl.KeyEnter || key == rl.KeyKpEnter {
					triggerPressed = true // GLFW make queue survives a release in the same host poll.
				}
				if !pointer.SuppressF10 || (key != rl.KeyF10 && key != rl.KeyLeftControl && key != rl.KeyRightControl) {
					anyKey = true
				}
			}
			for key := range heldKeys {
				if !graphics.keyDown(key) || !windowResponseMake(key, suppressEnter) {
					delete(heldKeys, key)
				}
			}
			for key := range responseKeys {
				if !graphics.keyDown(key) {
					delete(responseKeys, key)
				}
			}
			text := []rune{}
			for key := rl.GetCharPressed(); key != 0; key = rl.GetCharPressed() {
				if graphics.consumed[rl.KeyO] && (key == 'o' || key == 'O') || graphics.consumed[rl.KeyL] && (key == 'l' || key == 'L') || graphics.consumed[rl.KeyK] && (key == 'k' || key == 'K') {
					continue
				}
				if !suppressEnter || key != '\r' && key != '\n' {
					text = append(text, key)
				}
			}
			var functionKeys [9]bool
			alt := graphics.keyDown(rl.KeyLeftAlt) || graphics.keyDown(rl.KeyRightAlt)
			ctrl := ctrlHeld
			var flightKeys [11]bool
			flightCodes := [11]int32{rl.KeyEqual, rl.KeyMinus, rl.KeyNine, rl.KeyZero, rl.KeyC, rl.KeyV, rl.KeyZ, rl.KeyX, rl.KeyThree, rl.KeyEight, rl.KeyFive}
			if !alt && !ctrl && rl.IsWindowFocused() {
				for i, key := range flightCodes {
					flightKeys[i] = graphics.keyDown(key)
				}
			}
			if !alt && !ctrl {
				for i := range functionKeys {
					functionKeys[i] = graphics.keyDown(rl.KeyF1 + int32(i))
				}
			}
			gpsKey := ""
			wingmanOrder := ""
			if ctrl && !alt && rl.IsWindowFocused() {
				wingmanOrder = sampleWingmanOrderKey(graphics.keyPressed)
			}
			shiftHeld := graphics.keyDown(rl.KeyLeftShift) || graphics.keyDown(rl.KeyRightShift)
			if !alt && !ctrl && !shiftHeld {
				gpsKey = sampleGPSCommandKey(graphics.keyPressed)
			}
			flightModifiers := !alt && !ctrl && rl.IsWindowFocused()
			inputContext, _ := controllerContext(c)
			lastMessage, jettison := utilityKeys.sample(rl.IsWindowFocused(), inputContext == "flight", alt, ctrl, shiftHeld, graphics.keyDown(rl.KeyM), graphics.keyDown(rl.KeySpace))
			if options.FrontEnd.Rendering != nil && options.FrontEnd.Rendering.Flight != nil {
				options.FrontEnd.Rendering.Flight.RequireTerminalAck = true
			}
			if c.Screen == ScreenReplay && c.Viewer != nil && c.Viewer.Playback != nil {
				if p := c.Viewer.Playback.Preview(); p != nil && p.Flight != nil {
					p.Flight.RequireTerminalAck = true
				}
			}
			b := Buttons{LastMessage: lastMessage, Jettison: jettison, ReplayMap: alt && graphics.keyDown(rl.KeyM), ReplayResume: alt && graphics.keyDown(rl.KeyX), ReplayDemo: alt && graphics.keyDown(rl.KeyY), CompressionIncrease: flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyRightBracket), CompressionReset: flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyLeftBracket), WeaponTriggerPressed: !suppressEnter && flightModifiers && !shiftHeld && triggerPressed, WeaponTrigger: flightModifiers && !shiftHeld && ((!pointer.SuppressButtons && rl.IsMouseButtonDown(rl.MouseButtonLeft)) || !suppressEnter && (graphics.keyDown(rl.KeyEnter) || graphics.keyDown(rl.KeyKpEnter))), RocketSalvoKeys: [3]bool{flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyOne), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyTwo), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyFour)}, OrdnanceNext: flightModifiers && !shiftHeld && !utilityKeys.spaceConsumed && graphics.keyDown(rl.KeySpace), GPSOpen: !pointer.SuppressF10 && flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyF10), GPSKey: gpsKey, WingmanOrder: wingmanOrder, DefenseKeys: [4]bool{flightModifiers && !shiftHeld && !utilityKeys.mConsumed && graphics.keyDown(rl.KeyM), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeySlash), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyN), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeyPeriod)}, WaypointKeys: [2]bool{flightModifiers && !shiftHeld && graphics.keyDown(rl.KeySix), flightModifiers && !shiftHeld && graphics.keyDown(rl.KeySeven)}, InputTime: inputTime, PointerRelative: pointer.Relative, PointerDX: pointer.DX, PointerDY: pointer.DY, PointerEpoch: pointer.Reset, AltC: alt && graphics.keyDown(rl.KeyC), AltT: alt && graphics.keyDown(rl.KeyT), FlightKeys: flightKeys, FlightPause: pauseChord(graphics.keyDown(rl.KeyP), alt, ctrl, shiftHeld), FlightFocusLost: !rl.IsWindowFocused() || rl.IsWindowMinimized(), MenuHome: !alt && !ctrl && graphics.keyDown(rl.KeyHome), MenuEnd: !alt && !ctrl && graphics.keyDown(rl.KeyEnd), MenuTab: !alt && !ctrl && graphics.keyDown(rl.KeyTab) && !(graphics.keyDown(rl.KeyLeftShift) || graphics.keyDown(rl.KeyRightShift)), MenuBackTab: !alt && !ctrl && graphics.keyDown(rl.KeyTab) && (graphics.keyDown(rl.KeyLeftShift) || graphics.keyDown(rl.KeyRightShift)), PageUp: !alt && !ctrl && graphics.keyDown(rl.KeyPageUp), PageDown: !alt && !ctrl && graphics.keyDown(rl.KeyPageDown), SceneDirections: [4]bool{graphics.keyDown(rl.KeyLeft) || graphics.keyDown(rl.KeyKp4), graphics.keyDown(rl.KeyRight) || graphics.keyDown(rl.KeyKp6), graphics.keyDown(rl.KeyUp) || graphics.keyDown(rl.KeyKp8), graphics.keyDown(rl.KeyDown) || graphics.keyDown(rl.KeyKp2)}, FunctionKeys: functionKeys, ViewShift: graphics.keyDown(rl.KeyLeftShift) || graphics.keyDown(rl.KeyRightShift), AltS: alt && graphics.keyDown(rl.KeyS), X: x, Y: y, Inside: active, LeftMouse: !pointer.SuppressButtons && rl.IsMouseButtonDown(rl.MouseButtonLeft), RightMouse: !pointer.SuppressButtons && rl.IsMouseButtonDown(rl.MouseButtonRight), Space: !utilityKeys.spaceConsumed && graphics.keyDown(rl.KeySpace), Enter: !suppressEnter && (graphics.keyDown(rl.KeyEnter) || graphics.keyDown(rl.KeyKpEnter)), Escape: graphics.keyDown(rl.KeyEscape), AltQ: (graphics.keyDown(rl.KeyLeftAlt) || graphics.keyDown(rl.KeyRightAlt)) && graphics.keyDown(rl.KeyQ), AltE: (graphics.keyDown(rl.KeyLeftAlt) || graphics.keyDown(rl.KeyRightAlt)) && graphics.keyDown(rl.KeyE), Left: graphics.keyDown(rl.KeyLeft), Right: graphics.keyDown(rl.KeyRight), Up: graphics.keyDown(rl.KeyUp), Down: graphics.keyDown(rl.KeyDown), Backspace: graphics.keyDown(rl.KeyBackspace), Delete: graphics.keyDown(rl.KeyDelete), Close: closeRequested, ConfirmQuit: graphics.keyDown(rl.KeyY), Text: text, AnyKeyPressed: anyKey, AnyKeyDown: len(responseKeys) > 0}
			dxKey, dyKey := 0, 0
			if p := c.Rendering; focused && p != nil && p.GPS != nil && p.Flight != nil && !p.Flight.gpsNeedsRelease {
				dirs := b.SceneDirections
				for i, key := range [...]int32{rl.KeyLeft, rl.KeyRight, rl.KeyUp, rl.KeyDown} {
					dirs[i] = dirs[i] || graphics.keyPressed(key)
				}
				speed := c.Runtime.GPSSpeed()
				dxKey = gpsKeys[0].step(inputTime, dirs[0], dirs[1], speed)
				dyKey = gpsKeys[1].step(inputTime, dirs[2], dirs[3], speed)
				b.SceneDirections = [4]bool{}
				b.Left, b.Right, b.Up, b.Down = false, false, false, false
			} else {
				gpsKeys = [2]gpsArrow{}
			}
			b.portraitModifiers = ctrl && shiftHeld && alt
			mdx, mdy := float64(pointer.DX), float64(pointer.DY)
			if !pointer.Relative {
				mdx = float64(motion.X) * 320 / viewport.Width
				mdy = float64(motion.Y) * 200 / viewport.Height
			}

			b = gamepad.Merge(c, b, elapsed, mdx, mdy, alt, func(r rune) bool {
				if r >= 'a' && r <= 'z' {
					r -= 32
				}
				return graphics.keyDown(int32(r))
			})
			if b.LoadMission || b.SaveMission {
				request := saveMissionPoint
				if b.LoadMission {
					request = loadMissionPoint
				}
				blocked, _ = point.input(c, nil, request, closeRequested, &graphics)
			}
			if !blocked && b.GraphicsOptions {
				blocked, _ = graphics.input(&options, nil, false, true, closeRequested, &meter)
			}
			if blocked {
				break
			}
			previousButtons := latch.previous
			a := latch.ReadViewport(b, viewport)
			if dxKey != 0 || dyKey != 0 {
				if a.PointerReset || !a.PointerRelative {
					a.PointerDX, a.PointerDY = 0, 0
				}
				a.PointerRelative, a.PointerReset = true, false
				a.PointerDX += dxKey
				a.PointerDY += dyKey
			}
			if c.Screen == ScreenSettings && c.gps.required && rl.IsWindowFocused() {
				// Physical makes include the numeric keypad regardless of Num Lock.
				// Do not also consume the character queue for these same digits.
				a.Text = nil
				for _, r := range text {
					if r == '#' && len(keyMakes) > 0 {
						a.Text = append(a.Text, r)
						break
					}
				}
				for _, key := range keyMakes {
					switch {
					case alt && !ctrl && key >= rl.KeyF1 && key <= rl.KeyF5 && rl.IsKeyPressed(key):
						a.gpsSteps = append(a.gpsSteps, int(key-rl.KeyF1)+1)
					case !alt && !ctrl && key == rl.KeyE:
						a.Text = append(a.Text, 'E')
					case !alt && !ctrl && !shiftHeld && key >= rl.KeyZero && key <= rl.KeyNine:
						a.Text = append(a.Text, rune('0'+key-rl.KeyZero))
					case !alt && !ctrl && key >= rl.KeyKp0 && key <= rl.KeyKp9:
						a.Text = append(a.Text, rune('0'+key-rl.KeyKp0))
					}
				}
			}
			if gamepad.pointerOwned && !b.FlightFocusLost {
				actualPointerActive = true
			}

			a = c.editorArrowMakes(a, a.SceneDirections,
				[4]bool{rl.IsKeyPressed(rl.KeyLeft) || rl.IsKeyPressed(rl.KeyKp4), rl.IsKeyPressed(rl.KeyRight) || rl.IsKeyPressed(rl.KeyKp6), rl.IsKeyPressed(rl.KeyUp) || rl.IsKeyPressed(rl.KeyKp8), rl.IsKeyPressed(rl.KeyDown) || rl.IsKeyPressed(rl.KeyKp2)},
				[4]bool{rl.IsKeyPressedRepeat(rl.KeyLeft) || rl.IsKeyPressedRepeat(rl.KeyKp4), rl.IsKeyPressedRepeat(rl.KeyRight) || rl.IsKeyPressedRepeat(rl.KeyKp6), rl.IsKeyPressedRepeat(rl.KeyUp) || rl.IsKeyPressedRepeat(rl.KeyKp8), rl.IsKeyPressedRepeat(rl.KeyDown) || rl.IsKeyPressedRepeat(rl.KeyKp2)})

			if c.Screen == ScreenDebrief && crashInputRelease {
				// Key repeat and the character queue can outlive a physical make.
				// A crash has no dismissal, so only a new make can act on its result.
				held := len(heldKeys) > 0 || b.LeftMouse || b.RightMouse || b.Space || b.Enter
				if held && !a.Close && !a.Quit {
					a = Actions{}
				}
				crashInputRelease = held
			}
			if c.Screen == ScreenDebrief {
				// A bare Alt/Shift must not acknowledge a result while the user
				// is preparing a shortcut such as Alt+Q. Other screens retain
				// their accepted key handling; this is new debrief ownership.
				a.AnyKey = debriefKey && !crashInputRelease
			}
			if c.Screen == ScreenScene && c.Rendering != nil || c.Screen == ScreenReplay && c.Viewer != nil && c.Viewer.Practice {
				// Expansion keyboard profile: Space selects ordnance; Enter is Selector1.
				// Menus retain their separately established Space/Enter mapping.
				a = normalizeSceneSelectors(a, b.LeftMouse && !previousButtons.LeftMouse, b.RightMouse && !previousButtons.RightMouse, flightModifiers)
			}
			pointerReset := a.PointerReset
			// Collective repeats belong to logical flight input time, never host typematic.
			if c.Screen == ScreenOutfit {
				// Assignment commands are key edges, not text-editor auto-repeat.
				a.Text = nil
				for _, key := range []int32{rl.KeyP, rl.KeyH, rl.KeyD, rl.KeyL} {
					if graphics.keyPressed(key) {
						a.Text = append(a.Text, rune(key))
					}
				}
			}
			if branding.DeveloperTools && options.Development && options.MenuSmoke {
				a = menuTest.Next(c)
				if menuTest.Err != nil {
					return menuTest.Err
				}
			}
			if branding.DeveloperTools && options.Development && options.BriefingSmoke {
				a = briefingTest.Next(c)
				if briefingTest.Err != nil {
					return briefingTest.Err
				}
			}
			if branding.DeveloperTools && options.Development && options.PreflightSmoke {
				a = preflightTest.Next(c)
				if preflightTest.Err != nil {
					return preflightTest.Err
				}
			}
			if branding.DeveloperTools && options.Development && options.SceneSmoke {
				a = sceneTest.Next(c)
				if sceneTest.Err != nil {
					return sceneTest.Err
				}
			}
			wasQuit := c.Screen == ScreenQuit
			wasCrew := c.crewPointerPresented()
			if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" && c.Screen == ScreenScene && (a.AnyKey || a.Cancel || a.Quit || a.Close || a.FlightPause) {
				// Input receipt witness only; no second dispatch or simulation update.
				pointerWitnesses = append(pointerWitnesses, map[string]any{"frame": frame, "event": "flight_controller_input", "any_key": a.AnyKey, "cancel": a.Cancel, "quit": a.Quit, "close": a.Close, "focus_lost": a.FlightFocusLost, "focused": rl.IsWindowFocused(), "captured": pointer.Captured})
			}
			a.PointerReset = a.PointerReset || pointerReset
			if err := c.Handle(a); err != nil {
				if c.Message == "" {
					c.reportDiagnostic("menu", "Action incomplete", err)
				}
			}
			if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" && (wasCrew || c.crewPointerPresented()) && (a.PointerPressed || a.Selector1 || a.Enter || a.MenuHome || a.MenuEnd || a.MenuTab || a.MenuBackTab || a.Up || a.Down || a.PointerDX != 0 || a.PointerDY != 0 || a.PointerReset) {
				// Bounded diagnostics of real input; never a second dispatch/producer.
				w := map[string]any{"frame": frame, "event": "crew_controller_input", "selector1": a.Selector1, "selector2": a.Selector2, "enter": a.Enter, "pointer_pressed": a.PointerPressed, "inside": a.Inside, "raw_logical": [2]int{a.X, a.Y}, "relative": a.PointerRelative, "delta": [2]int{a.PointerDX, a.PointerDY}, "reset": a.PointerReset, "captured": pointer.Captured, "buttons_suppressed": pointer.SuppressButtons, "draw_pointer": options.DrawPointer, "controller_pointer": [2]int{c.Office.PointerX, c.Office.PointerY}, "controller_inside": c.Office.PointerInside, "screen": c.Screen}
				if c.Debrief != nil {
					w["page"], w["crew_selection"] = c.Debrief.Page, c.Debrief.CrewSelection
					if c.Debrief.Pending.CrewChoices != nil {
						w["recipients"] = append([]int(nil), c.Debrief.Pending.CrewChoices.Recipients...)
					}
				}
				pointerWitnesses = append(pointerWitnesses, w)
			}
			if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" && (a.WeaponTriggerHeld != lastFlightTrigger || a.WeaponTriggerPressed) && c.Rendering != nil && c.Rendering.Flight != nil {
				r := c.Rendering.Flight
				flightTriggerWitnesses = append(flightTriggerWitnesses, map[string]any{"frame": frame, "time_ns": a.InputTime, "normalized_trigger": a.WeaponTriggerHeld, "normalized_press": a.WeaponTriggerPressed, "logical_trigger": r.commandInput.Trigger, "release_gate": r.requireRelease, "steps": r.Steps, "input_logical_ns": r.commandInput.elapsed, "input_sample_ns": r.commandInput.sampleElapsed, "station": c.Rendering.Initialized.SelectedStation, "screen": c.Screen})
				lastFlightTrigger = a.WeaponTriggerHeld
			}
			if branding.DeveloperTools && options.Development && c.Screen == ScreenScene && c.Rendering.Inspection && !a.Quit && !wasQuit {
				// A modal response (notably N) must not also single-step/navigation.
				if rl.IsKeyPressed(rl.KeyP) {
					c.Rendering.Paused = !c.Rendering.Paused
				}
				if c.Rendering.Paused && (rl.IsKeyPressed(rl.KeyPeriod) || rl.IsKeyPressed(rl.KeyN)) {
					if err := c.StepRendering(1); err != nil {
						return err
					}
				}
				if rl.IsKeyPressed(rl.KeyV) {
					c.Rendering.Cockpit.Arrangement = (c.Rendering.Cockpit.Arrangement + 1) % 4
					c.Rendering.Dirty = true
				}
				if rl.IsKeyPressed(rl.KeyTab) {
					c.Rendering.Cockpit.CameraMode ^= 1
					c.Rendering.Dirty = true
				}
				axis := func(positive, negative int32) float64 {
					var n float64
					if graphics.keyDown(positive) {
						n++
					}
					if graphics.keyDown(negative) {
						n--
					}
					return n
				}
				c.MoveInspectionCamera(elapsed, axis(rl.KeyW, rl.KeyS), axis(rl.KeyD, rl.KeyA), axis(rl.KeyR, rl.KeyF), axis(rl.KeyRight, rl.KeyLeft), axis(rl.KeyUp, rl.KeyDown))
			}
			if wasQuit && c.Screen != ScreenQuit {
				// Suppress only the response keys still held, not the user's next
				// distinct character if typing resumes immediately after dismissal.
				for key := range heldKeys {
					responseKeys[key] = true
				}
				latch.SuppressTextUntilRelease()
			}
			o = c.Office
		case options.FrontEnd == nil:
			o.SetPointer(x, y, active)
		}
		if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" && (pointer.Acquire || pointer.Release || pointer.Reset || pointer.DX != 0 || pointer.DY != 0) {
			witness := map[string]any{"frame": frame, "captured": pointer.Captured, "acquire": pointer.Acquire, "release": pointer.Release, "reset": pointer.Reset, "buttons_suppressed": pointer.SuppressButtons, "f10_suppressed": pointer.SuppressF10, "logical": [2]int{pointer.X, pointer.Y}, "delta": [2]int{pointer.DX, pointer.DY}, "backend_delta": [2]float32{motion.X, motion.Y}, "focused": rl.IsWindowFocused(), "minimized": rl.IsWindowMinimized()}
			if options.FrontEnd != nil {
				witness["screen"] = options.FrontEnd.Screen
				if store := options.FrontEnd.Store; store != nil {
					witness["revision"] = store.State().Revision
				}
			}
			pointerWitnesses = append(pointerWitnesses, witness)
		}
		// The native cursor must stay hidden even when the application
		// pointer is suppressed during the mission and paper animations.
		transitioning := options.FrontEnd != nil && options.FrontEnd.transitionWithoutPointer()
		shouldHide := (actualPointerActive || (active && transitioning)) && rl.IsWindowFocused() && options.DrawPointer
		if !pointer.Captured && shouldHide != hidden {
			if shouldHide {
				rl.HideCursor()
			} else {
				rl.ShowCursor()
			}
			hidden = shouldHide
		}
		if pointer.Captured {
			hidden = true
		}
		if branding.DeveloperTools && options.Development && options.FrontEnd == nil && (rl.IsKeyPressed(rl.KeyP) || rl.IsKeyPressed(rl.KeySpace)) {
			paused = !paused
		}
		if (options.Development && options.FrontEnd == nil && rl.IsKeyPressed(rl.KeyC)) || (options.FrontEnd == nil && active && o.HoverKey == 6 && rl.IsMouseButtonPressed(rl.MouseButtonLeft)) {
			o.CycleComputerMode()
		}
		if branding.DeveloperTools && options.Development && options.FrontEnd == nil && paused && (rl.IsKeyPressed(rl.KeyN) || rl.IsKeyPressed(rl.KeyPeriod)) {
			o.Tick()
		}
		for ticks := clock.Advance(elapsed, paused || blocked); ticks > 0; ticks-- {
			if options.FrontEnd != nil {
				if err := options.FrontEnd.Tick(); err != nil {
					return err
				}
			} else {
				o.Tick()
			}
		}
		if options.FrontEnd != nil && !blocked {
			if err := options.FrontEnd.AdvanceStartup(elapsed); err != nil {
				return err
			}
			// Preparation failures are logged once by their reached outcome owner.
			_ = options.FrontEnd.AdvanceSceneInitialization(elapsed)
			suspended := !rl.IsWindowFocused() || rl.IsWindowMinimized() || options.FrontEnd.Screen == ScreenQuit
			if !suspended && !crashClockSuspended {
				wasCrash := options.FrontEnd.Screen == ScreenCrash
				if err := options.FrontEnd.advanceCrashClock(elapsed); err != nil {
					return err
				}
				if wasCrash && options.FrontEnd.Screen == ScreenDebrief {
					b := latch.previous
					crashInputRelease = len(heldKeys) > 0 || b.LeftMouse || b.RightMouse || b.Space || b.Enter
				}
			}
			crashClockSuspended = suspended
			if err := options.FrontEnd.AdvanceReplay(elapsed); err != nil {
				options.FrontEnd.recordDiagnostic(slog.LevelWarn, "replay", "Replay update rejected", err)
			}
			if err := options.FrontEnd.AdvanceRendering(elapsed); err != nil {
				return err
			}
		}
		if audio != nil {
			options.FrontEnd.audioFocusPaused = blocked || !rl.IsWindowFocused() || rl.IsWindowMinimized()
			syncFrontEndAudio(audio, options.FrontEnd)
			if (options.SceneSmoke || options.Development) && options.CaptureDirectory != "" {
				c := options.FrontEnd
				key := fmt.Sprintf("%s-%t", c.Screen, c.sceneEndConfirmation)
				if c.SceneEntry != nil {
					key += fmt.Sprint(c.SceneEntry.Stage)
				}
				if options.Development {
					status := audio.Status()
					key += fmt.Sprintf("/%d/%d/%t", status.InitializationCommands, status.EffectCommands, status.EffectsEnabled)
					if status.Rotor != nil {
						key += fmt.Sprintf("/%d", status.Rotor.Commands)
					}
				}
				if key != lastAudioBoundary {
					audioBoundaries = append(audioBoundaries, map[string]any{"frame": frame, "screen": c.Screen, "previous_screen": c.previousScreen, "audio": audio.Status()})
					lastAudioBoundary = key
				}
			}
		}
		if audio == nil && options.FrontEnd != nil {
			c := options.FrontEnd
			if owner := c.crashOwner(); owner != nil && (c.Screen != ScreenReplay || !c.Viewer.Fast && !c.Viewer.Next && !c.Viewer.fastSpeechBatch && !c.Viewer.skipCrash && c.Viewer.DemoSkip == 0) {
				owner.beginCrashPresentation(false)
			}
		}
		var gpuFrame rl.Texture2D
		world.rain = 0
		world.timing = meter != nil
		world.milliseconds = 0
		if graphics.menu == nil {
			world.preview = false
		}
		// Practice resumes the ordinary flight inside the playback engine.
		world.viewer = nil
		world.point = nil
		world.options = nil
		world.surfacePreview = graphics.surfacePreview
		world.pointer = actualPointerActive
		worldScene := options.FrontEnd
		if worldScene != nil && worldScene.Screen == ScreenReplay && worldScene.Viewer != nil && worldScene.Viewer.Playback != nil && !worldScene.Viewer.Map {
			if !worldScene.Viewer.Practice {
				world.viewer = worldScene
			}
			worldScene = worldScene.Viewer.Playback.Engine
		}
		if world.session != nil && (worldScene == nil || worldScene.Rendering == nil) {
			world.unload()
		}
		var compositionStart time.Time
		var sceneRedrawn bool
		if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" {
			sceneRedrawn = options.FrontEnd != nil && options.FrontEnd.Screen == ScreenScene && options.FrontEnd.Rendering.Dirty
			compositionStart = time.Now()
		}
		if options.GPU.OpenGL && world.device != nil && worldScene != nil && worldScene.Screen == ScreenScene && worldScene.fade != nil && worldScene.fade.From != nil && worldScene.fade.Tick < worldScene.fade.LegTicks && worldScene.crash == nil {
			// The first half contains only the outgoing retained page.
			rgba = worldScene.applySceneFade(worldScene.fade.From)
		} else if point.fadeIn && point.beforeGL != nil && world.target != nil {
			world.target.Compose(point.beforeGL)
			rl.Viewport(0, 0, int32(rl.GetRenderWidth()), int32(rl.GetRenderHeight()))
			gpuFrame = rl.Texture2D{ID: world.target.Texture(), Width: world.target.W, Height: world.target.H, Mipmaps: 1, Format: rl.UncompressedR8g8b8a8}
		} else if point.fadeIn && point.before != nil {
			rgba = point.before
		} else if point.open {
			world.point = &point
			gpuFrame, err = world.frame(worldScene, options.GPU)
			if err != nil {
				world.fallback(err)
				point.beforeGL = nil
			}
			if gpuFrame.ID == 0 {
				rgba, err = point.compose(options.FrontEnd)
			}
		} else if graphics.menu != nil {
			g := graphics.menu
			if !g.shortcut {
				world.options = g
			}
			if !world.failed || g.choseRenderer {
				gpuFrame, err = world.candidate(options.FrontEnd, g.gpu)
			}
			if err != nil {
				failure := err
				err = nil
				// An unavailable camera simply returns an empty texture without
				// error. Compilation/allocation failures abort the transaction.
				if graphics.restoreRuntime(&options, rl.SetTargetFPS) || g.choseRenderer {
					logNotice, noticeInk, logNoticeUntil = "OpenGL unavailable. Previous renderer restored.", rl.White, time.Now().Add(6*time.Second)
					fmt.Printf("GL5 rejected preview: %v\n", failure)
					if g.shortcut {
						graphics.menu = nil
					}
					g.choseRenderer = false
					continue
				}
				world.fallback(failure)
			}
			if !g.shortcut && gpuFrame.ID == 0 {
				rgba, err = g.compose(options.FrontEnd)
			} else if gpuFrame.ID == 0 {
				rgba, err = options.FrontEnd.renderRGBA(false, rgba)
			}
		} else if options.FrontEnd != nil {
			showPointer := actualPointerActive || options.FrontEnd.keyboardHotspot == options.FrontEnd.Screen
			gpuFrame, err = world.frame(worldScene, options.GPU)
			if err != nil {
				world.fallback(err)
				logNotice, noticeInk, logNoticeUntil = "OpenGL unavailable. Using software.", rl.White, time.Now().Add(6*time.Second)
			}
			if gpuFrame.ID == 0 {
				rgba, err = options.FrontEnd.renderRGBA(showPointer && options.DrawPointer, rgba)
			}
		} else {
			rgba, err = assetdata.FrameRGBA(o.Frame(actualPointerActive && options.DrawPointer), o.Assets.Palette)
		}
		if err != nil {
			return err
		}
		if options.FrontEnd != nil && options.FrontEnd.Screen == ScreenScene {
			rl.SetWindowTitle(MainWindowTitle)
			if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" {
				size := [2]int{rgba.Rect.Dx(), rgba.Rect.Dy()}
				if gpuFrame.ID != 0 {
					size = [2]int{int(gpuFrame.Width), int(gpuFrame.Height)}
				}
				sceneTimings = append(sceneTimings, sceneFrameTiming{options.FrontEnd.Rendering.GPS != nil, size, frame, [2]int{int(rl.GetScreenWidth()), int(rl.GetScreenHeight())}, float64(time.Since(compositionStart).Nanoseconds()) / 1e6, float64(rl.GetFrameTime()) * 1000, sceneRedrawn, options.FrontEnd.Rendering.Stats.Primitives, options.FrontEnd.Rendering.Cockpit.CameraMode})
			}
		} else {
			rl.SetWindowTitle(MainWindowTitle)
		}
		if worldScene != nil {
			worldScene.gpuPresented = gpuFrame.ID != 0
		}

		if graphics.menu == nil {
			world.finishPreview()
		}
		if audio != nil {
			gain := world.rain
			if gpuFrame.ID == 0 || dryAudio {
				gain = 0
			}
			if gain != 0 || lastRain != 0 {
				preview := graphics.menu != nil && graphics.menu.page == debugWeather && rl.IsWindowFocused() && !rl.IsWindowMinimized()
				audio.SetRainPreview(gain, preview)
				lastRain = gain
			}
		}
		if gpuFrame.ID == 0 || !world.timing {
			if world.device != nil {
				world.device.ResetClock()
			}
		}
		if gpuFrame.ID == 0 {
			if opening.ID != 0 {
				if int(opening.Width) == rgba.Rect.Dx() && int(opening.Height) == rgba.Rect.Dy() {
					rl.UnloadTexture(texture)
					texture, opening = opening, rl.Texture2D{}
				} else if graphics.menu == nil {
					rl.UnloadTexture(opening)
					opening = rl.Texture2D{}
				}
			}
			if int(texture.Width) != rgba.Rect.Dx() || int(texture.Height) != rgba.Rect.Dy() {
				replacement := rl.LoadTextureFromImage(rl.NewImage(rgba.Pix, int32(rgba.Rect.Dx()), int32(rgba.Rect.Dy()), 1, rl.UncompressedR8g8b8a8))
				if replacement.ID == 0 {
					if graphics.restoreRuntime(&options, rl.SetTargetFPS) {
						if graphics.menu.shortcut {
							graphics.menu = nil
						}
						noticeInk = rl.White
						logNotice = "Could not allocate the new picture. Previous graphics restored."
						logNoticeUntil = time.Now().Add(6 * time.Second)
						continue
					}
					return fmt.Errorf("could not upload changed simulation target")
				}
				if graphics.menu != nil && opening.ID == 0 {
					opening = texture
				} else {
					rl.UnloadTexture(texture)
				}
				texture = replacement
				rl.SetTextureFilter(texture, rl.FilterPoint)
			} else {
				rl.UpdateTexture(texture, rgba)
			}
		}
		if graphics.confirmAfterUpload {
			if graphics.menu.shortcut {
				g := graphics.menu
				label := g.gpu.Renderer(g.draft.runtime)
				if label == configuration.Integer {
					label += " (Original distances)"
				}
				if g.gpu.OpenGL && gpuFrame.ID == 0 {
					label += " selected (software view)"
				}
				logNotice, noticeInk, logNoticeUntil = label+" - temporary", rl.White, time.Now().Add(1500*time.Millisecond)
			}
			if msg := graphics.confirm(&options); msg != "" {
				logNotice, noticeInk, logNoticeUntil = msg, rl.White, time.Now().Add(6*time.Second)
			}
		}
		// EndDrawing charges swap time against the same fractional frame budget.
		deviceChoice, rate := options.GPU, options.Runtime.PresentationFPS
		if g := graphics.menu; g != nil {
			deviceChoice, rate = g.gpu, g.draft.runtime.PresentationFPS
		}
		if rate != lastFPS {
			rl.SetTargetFPS(int32(rate))
			lastFPS = rate
		}
		wantSync := deviceChoice.OpenGL && world.device != nil && !world.failed && deviceChoice.VSync
		if wantSync != synced {
			setSwapInterval(wantSync)
			synced = wantSync
		}
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		display := texture
		if gpuFrame.ID != 0 {
			display = gpuFrame
		}
		srcRect := rl.Rectangle{Width: float32(display.Width), Height: float32(display.Height)}
		if layout := rasterlayout.FromPixels(int(display.Width) * int(display.Height)); layout != nil {
			srcRect.Y = float32(layout.Top)
			srcRect.Height = float32(layout.PictureHeight)
		}
		if gpuFrame.ID != 0 {
			srcRect.Height = -srcRect.Height
		}
		tint := rl.White
		if gpuFrame.ID != 0 && worldScene != nil && worldScene.fade != nil {
			f := worldScene.fade
			amount := f.Tick
			if f.From != nil {
				amount -= f.LegTicks
			}
			v := uint8(255 * min(f.LegTicks, max(0, amount)) / max(1, f.LegTicks))
			tint = rl.NewColor(v, v, v, 255)
		}
		rl.DrawTexturePro(display, srcRect, rl.Rectangle{X: float32(viewport.X), Y: float32(viewport.Y), Width: float32(viewport.Width), Height: float32(viewport.Height)}, rl.Vector2{}, 0, tint)

		if alpha := point.alpha(); alpha > 0 {
			rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()), rl.NewColor(0, 0, 0, alpha))
		}
		if notice := diagnostics.TakeNotice(); notice != "" {
			noticeInk = rl.NewColor(255, 92, 92, 255)
			logNotice = notice
			logNoticeUntil = time.Now().Add(15 * time.Second)
		}
		if logNotice != "" && time.Now().Before(logNoticeUntil) {
			y := int(rl.GetScreenHeight()) - 76
			rl.DrawRectangle(4, int32(y), int32(rl.GetScreenWidth()-8), 72, rl.NewColor(0, 0, 0, 235))
			drawStartupText(logNotice, 10, y+4, rl.GetScreenWidth()-20, 14, noticeInk)
		}
		if meter != nil {
			drawWorldOverlay(meter, world.sample.text(world.vendor, world.renderer), activeRenderer(options.FrontEnd, gpuFrame.ID != 0 || worldScene != nil && worldScene.crash != nil && worldScene.crash.hardware), world.milliseconds)
		}
		if result := shots.capture(screenshotCount); result != "" {
			logNotice, noticeInk, logNoticeUntil = result, rl.White, time.Now().Add(3*time.Second)
		}
		endGameDrawing(level)
		if options.OnStarted != nil {
			options.OnStarted()
			options.OnStarted = nil
		}
		point.markPresented()
		meter.Presented()
		if branding.DeveloperTools && options.FrontEnd != nil && options.Development && options.CaptureDirectory != "" {
			probe := options.FrontEnd.windowProbe()
			// Cursor progression is payload, not a new UI boundary every physics step.
			key := string(options.FrontEnd.Screen)
			if v := options.FrontEnd.Viewer; v != nil {
				key += fmt.Sprintf("/%t/%t/%t/%t/%t/%t/%d/%s/%s", v.Stopped, v.Practice, v.Fast, v.Next, v.Map, v.Demo, v.Actor, v.Playback.Divergence, v.Playback.Engine.Screen)
			}
			if e := options.FrontEnd.Editor; e != nil {
				key += fmt.Sprintf("/%s/%s/%t/%d/%s", e.Stage, e.Status, e.Held, e.Option, e.ShadowError)
			}
			if f := options.FrontEnd.Files; f != nil {
				key += fmt.Sprintf("/%d/%s/%t", len(f.Entries), f.Status, f.Editing)
			}
			if v := options.FrontEnd.Viewer; v != nil && v.Practice {
				key += fmt.Sprintf("/%d/%d", v.Playback.Preview().Flight.State.Rotor, v.Playback.Preview().Flight.State.Collective)
			}
			if l := options.FrontEnd.Library; l != nil {
				key += fmt.Sprintf("/%d/%d/%t/%s", len(l.Entries), l.Selected, l.Editing, l.Status)
			}
			if key != probeKey {
				probeKey = key
				probeSequence++
				probe["frame"] = frame
				data, _ := json.MarshalIndent(probe, "", "  ")
				if _, err = assetdata.WriteNew(options.CaptureDirectory, fmt.Sprintf("ui-%06d.json", probeSequence), data); err != nil {
					return err
				}
			}
		}
		if options.FrontEnd != nil {
			options.FrontEnd.MarkScenePresented()
		}
		// Everything after presentation in this block is for requested capture checkpoints.
		if !branding.DeveloperTools || !options.Development || options.SmokeFrames <= 0 {
			continue
		}
		screenKey := ""
		if options.MenuSmoke || options.StartupSmoke || options.BriefingSmoke || options.PreflightSmoke || options.SceneSmoke {
			screenKey = string(options.FrontEnd.Screen)
			if store := options.FrontEnd.Store; store != nil {
				screenKey = fmt.Sprintf("%s-r%d", screenKey, store.State().Revision)
			}
			if options.FrontEnd.Screen == ScreenStartup {
				p := options.FrontEnd.Startup
				divisor := 100
				if p.Stage == 0 {
					divisor = 10
				}
				screenKey = fmt.Sprintf("startup-%d-%d", p.Stage, p.Frame/divisor)
			}
			if options.FrontEnd.Screen == ScreenScene && options.FrontEnd.Rendering.GPS != nil {
				g := options.FrontEnd.Rendering.GPS
				screenKey += fmt.Sprintf("-gps-low%t-edit%t", g.Low, g.Editing)
			}
			if options.FrontEnd.Draft != nil {
				screenKey += fmt.Sprintf("_editor%d", options.FrontEnd.Draft.Stage)
			}
			if options.FrontEnd.Mission != nil {
				screenKey += fmt.Sprintf("-page%d-settings%v-message%s", options.FrontEnd.Mission.Page, options.FrontEnd.Mission.Settings.Values(), options.FrontEnd.Message)
			}
			if options.FrontEnd.Mission != nil && options.FrontEnd.Mission.Ordnance != nil && options.FrontEnd.Screen == ScreenOrdnance {
				screenKey += fmt.Sprint(options.FrontEnd.Mission.Ordnance.stack)
			}
			if options.FrontEnd.Screen == ScreenScene {
				screenKey += fmt.Sprintf("-camera%d-arrangement%d", options.FrontEnd.Rendering.Cockpit.CameraMode, options.FrontEnd.Rendering.Cockpit.Arrangement)
				if branding.DeveloperTools && options.SceneSmoke {
					screenKey += fmt.Sprintf("-flight-step%d", sceneTest.Step)
				}
			}
			if options.FrontEnd.Screen == ScreenSceneInitialization {
				screenKey += fmt.Sprintf("-stage%d", options.FrontEnd.SceneEntry.Stage)
			}
			if options.FrontEnd.Screen == ScreenSettings {
				screenKey += fmt.Sprintf("-help%d-%t", options.FrontEnd.Mission.settingsHover, options.FrontEnd.Mission.SettingsHelp.Detailed)
			}
			if options.FrontEnd.sceneConfirmationPresented() {
				screenKey += fmt.Sprintf("-from%s-end%t", options.FrontEnd.previousScreen, options.FrontEnd.sceneEndConfirmation)
			}
		}
		if screenKey != lastScreenKey {
			lastScreenKey, stableScreenFrames = screenKey, 0
		} else {
			stableScreenFrames++
		}
		// A screen-change checkpoint can read the previous front buffer on some
		// compositors. Wait for repeated presentations before taking a witness.
		captureScenario := options.MenuSmoke || options.StartupSmoke || options.BriefingSmoke || options.PreflightSmoke || options.SceneSmoke
		fadeComplete := options.FrontEnd == nil || options.FrontEnd.fade == nil
		captureMenu := captureScenario && fadeComplete && stableScreenFrames >= 3 && !capturedScreens[screenKey]
		stableCapture := fadeComplete && (!captureScenario || stableScreenFrames >= 3)
		if branding.DeveloperTools && options.Development && options.SmokeFrames > 0 && stableCapture && (captureMenu || frame == 20 || frame == 50 || frame == 80 || frame == options.SmokeFrames-1) {
			if captureMenu {
				capturedScreens[screenKey] = true
			}
			checkpoint := smokeCheckpoint{Frame: frame, Window: [2]int{int(rl.GetScreenWidth()), int(rl.GetScreenHeight())}, Viewport: viewport, LogicalPointer: [2]int{x, y}, HoverKey: o.HoverKey, Ticks: o.TickCount, CursorHidden: hidden, Focused: rl.IsWindowFocused(), SmokePointer: captureScenario, StartupStage: -1, StartupFrame: -1}
			if options.FrontEnd != nil {
				checkpoint.Screen = options.FrontEnd.Screen
				if options.FrontEnd.startupPresented() {
					checkpoint.StartupStage = options.FrontEnd.Startup.Stage
					checkpoint.StartupFrame = options.FrontEnd.Startup.Frame
				}
			}
			checkpoints = append(checkpoints, checkpoint)
			if branding.DeveloperTools && options.CaptureDirectory != "" {
				// The binding's TakeScreenshot prepends raylib's storage directory even
				// to absolute names. Read the framebuffer and use our checked writer.
				capture := rl.LoadImageFromScreen()
				data := rl.ExportImageToMemory(*capture, ".png")
				rl.UnloadImage(capture)
				if len(data) == 0 {
					return fmt.Errorf("framebuffer PNG export failed")
				}
				if _, err = assetdata.WriteNew(options.CaptureDirectory, fmt.Sprintf("window-%03d.png", frame), data); err != nil {
					return err
				}
				if options.FrontEnd != nil {
					if err = writeDevelopmentCheckpoint(options.CaptureDirectory, frame, options.FrontEnd); err != nil {
						return err
					}
				}
			}
		}
	}
	if branding.DeveloperTools && options.Development && options.CaptureDirectory != "" {
		data, err := assetdata.JsonBytes(pointerWitnesses)
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "pointer-capture.json", data); err != nil {
			return err
		}
	}
	if (options.SceneSmoke || options.Development) && options.CaptureDirectory != "" {
		data, err := assetdata.JsonBytes(audioBoundaries)
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "audio-boundaries.json", data); err != nil {
			return err
		}
	}
	if options.SceneSmoke && sceneTest.Step != renderingSmokeSteps {
		return fmt.Errorf("scene smoke incomplete:%d/%d", sceneTest.Step, renderingSmokeSteps)
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" && options.SceneSmoke {
		data, err := assetdata.JsonBytes(sceneTest.Trace)
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "scene-actions.json", data); err != nil {
			return err
		}
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" && len(sceneTimings) > 0 {
		data, err := assetdata.JsonBytes(scenePerformanceReport(sceneTimings))
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "scene-performance.json", data); err != nil {
			return err
		}
	}
	if audio != nil && options.CaptureDirectory != "" {
		data, audioErr := assetdata.JsonBytes(audio.Status())
		if audioErr != nil {
			return audioErr
		}
		if _, audioErr = assetdata.WriteNew(options.CaptureDirectory, "audio-playback.json", data); audioErr != nil {
			return audioErr
		}
	}
	if options.PreflightSmoke && preflightTest.Step != 22 {
		return fmt.Errorf("preflight smoke incomplete:%d/22", preflightTest.Step)
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" && options.PreflightSmoke {
		data, err := assetdata.JsonBytes(struct {
			Trace         []menuSmokeRecord `json:"actions"`
			SaveDirectory string            `json:"scratch_save_directory"`
		}{preflightTest.Trace, options.FrontEnd.Store.Directory})
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "preflight-actions.json", data); err != nil {
			return err
		}
	}
	if options.MenuSmoke && menuTest.Step != 20 {
		return fmt.Errorf("menu smoke incomplete: %d/20 actions", menuTest.Step)
	}
	if options.BriefingSmoke && briefingTest.Step != 16 {
		return fmt.Errorf("briefing smoke incomplete:%d/16", briefingTest.Step)
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" && options.BriefingSmoke {
		data, err := assetdata.JsonBytes(struct {
			Trace         []menuSmokeRecord `json:"actions"`
			SaveDirectory string            `json:"scratch_save_directory"`
		}{briefingTest.Trace, options.FrontEnd.Store.Directory})
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "briefing-actions.json", data); err != nil {
			return err
		}
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" && options.MenuSmoke {
		data, err := assetdata.JsonBytes(struct {
			Trace         []menuSmokeRecord `json:"actions"`
			SaveDirectory string            `json:"scratch_save_directory"`
		}{menuTest.Trace, options.FrontEnd.Store.Directory})
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "menu-actions.json", data); err != nil {
			return err
		}
	}
	if branding.DeveloperTools && options.CaptureDirectory != "" {
		data, err := assetdata.JsonBytes(struct {
			Checkpoints []smokeCheckpoint `json:"checkpoints"`
			Scope       string            `json:"scope"`
		}{checkpoints, "Own native window; programmatic resize and logical pointer path. Not an original-game capture or manual OS-input verification."})
		if err != nil {
			return err
		}
		if _, err = assetdata.WriteNew(options.CaptureDirectory, "window-checkpoints.json", data); err != nil {
			return err
		}
		triggerData, e := json.MarshalIndent(flightTriggerWitnesses, "", "  ")
		if e != nil {
			return e
		}
		if _, e = assetdata.WriteNew(options.CaptureDirectory, "flight-trigger.json", append(triggerData, '\n')); e != nil {
			return e
		}
	}
	return nil
}

func debriefResponseKey(key int32) bool {
	switch key {
	case rl.KeyLeftAlt, rl.KeyRightAlt, rl.KeyLeftControl, rl.KeyRightControl, rl.KeyLeftShift, rl.KeyRightShift, rl.KeyLeftSuper, rl.KeyRightSuper, rl.KeyCapsLock, rl.KeyNumLock, rl.KeyScrollLock:
		return false
	default:
		return key != 0
	}
}

// A physical Alt make may arrive a poll before Enter. It is a modifier, never
// an "any key" acknowledgment; otherwise the modal would close before the
// complete window chord can be recognized. Actual Alt commands keep their
// separately sampled owner, and ordinary Enter is unchanged.
func windowResponseMake(key int32, suppressEnter bool) bool {
	if key == rl.KeyLeftAlt || key == rl.KeyRightAlt {
		return false
	}
	return !suppressEnter || key != rl.KeyEnter && key != rl.KeyKpEnter
}

func drawPerformanceOverlay(meter *presentationstats.Meter, gpu string) {
	if meter == nil {
		return
	}
	drawWorldOverlay(meter, " "+gpu, "UI", 0)
}
func activeRenderer(c *FrontEnd, hardware bool) string {
	if hardware {
		return "GL"
	}
	if c != nil && c.Screen == ScreenReplay && c.Viewer != nil && c.Viewer.Playback != nil {
		c = c.Viewer.Playback.Engine
	}
	if c == nil || c.Screen != ScreenScene || c.Rendering == nil || c.Rendering.GPS != nil {
		return "UI"
	}
	if c.Rendering.Scene.FloatingGeometry {
		return "FP"
	}
	return "INT"
}
func drawWorldOverlay(meter *presentationstats.Meter, gpu, active string, ms float64) {
	fps, cpu, _ := strings.Cut(meter.Text, " | ")
	timing := ""
	if ms > 0 && active == "GL" {
		timing = fmt.Sprintf("%.2fms", ms)
	}
	fields := [5]string{active, fps, cpu, "GPU" + gpu, timing}
	// The raylib font is proportional. Reserve measured cells rather than
	// padding the whole string with space glyphs that change the layout.
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	size := int32(10)
	if h >= 720 && w >= 664 {
		size = 20
	}
	pad := max(int32(2), size/4)
	widths := [5]int32{}
	total := 2 * pad
	for i, s := range [...]string{"MMM", "FPS 8888.8", "CPU 8888%", "GPU* 888%", "888.88ms"} {
		widths[i] = rl.MeasureText(s, size) + pad
		total += widths[i]
	}
	gap := rl.MeasureText("|", size) + 2*pad
	total += 4 * gap
	x := max(int32(0), w-total-4)
	rl.DrawRectangle(x, 4, total, size+6, rl.NewColor(0, 0, 0, 220))
	x += pad
	for i, str := range fields {
		x += widths[i]
		rl.DrawText(str, x-rl.MeasureText(str, size), 7, size, rl.RayWhite)
		if i != 4 {
			rl.DrawText("|", x+pad, 7, size, rl.RayWhite)
			x += gap
		}
	}
}

// Raylib's desktop backend changes the current context's swap interval.
// Drivers and compositors may override this hint.
func setSwapInterval(on bool) {
	if on {
		rl.SetWindowState(rl.FlagVsyncHint)
	} else {
		rl.ClearWindowState(rl.FlagVsyncHint)
	}
}
