package desktop

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/desktop/executor"

	"github.com/go-gl/glfw/v3.3/glfw"
)

// _thread is a global variable holding a pointer to the singleton MainThread instance for managing serialized execution.
var _thread *executor.MainThread

// init initializes the main thread executor and assigns it to the global _thread variable.
func init() {
	_thread = executor.NewMainThread()
}

// WindowPos represents the position and size of a window with x, y coordinates and width, height dimensions.
type WindowPos struct {
	xPos int

	yPos int

	width int

	height int
}

// Window represents a graphical application window and manages its configuration, state, input, and rendering behavior.
type Window struct {
	ctx                api.IContext
	player             *config.Player
	th                 *executor.MainThread
	window             *glfw.Window
	cfg                WindowConfig
	bounds             Rect
	vsync              int
	cursorVisible      bool
	cursorInsideWindow bool
	restore            WindowPos
	fbW, fbH           int

	input *WindowInput
	//prevInp, currInp, tempInp *WindowInput

	renderPrepareFn          func() error
	renderAdvanceFn          func(time.Duration)
	renderStartFn            func(int, int, int, int)
	playerMouseMoveFn        func(float64, float64)
	playerMovesFn            func(float64, bool, bool, bool, bool)
	playerThrowFn            func()
	playerFireFn             func()
	playerUseFn              func()
	playerDuckingToggleFn    func()
	playerJumpFn             func(multi bool)
	toggleShadowsFn          func()
	toggleBoundingBoxDebugFn func()
	enableClearFn            func()
	decreaseFlashFactorFn    func()
	increaseFlashFactorFn    func()
	toggleArmFn              func()
	toggleSniperFn           func()
	enterVehicleFn           func()
	exitVehicleFn            func()
	vehicleControlsFn        func(float64, float64, float64, bool)
}

// currWin holds a pointer to the currently active Window instance, ensuring only one context is active at a time.
var _currWin *Window

// NewGLWindow creates and initializes a new OpenGL window using the specified context and window configuration.
func NewGLWindow(ctx api.IContext, cfg WindowConfig, player *config.Player) *Window {
	vsync := 0
	if cfg.VSync {
		vsync = 1
	}
	w := &Window{
		ctx:           ctx,
		th:            _thread,
		cfg:           cfg,
		player:        player,
		cursorVisible: true,
		input:         NewWindowInput(),
		vsync:         vsync,
		fbW:           0,
		fbH:           0,
	}
	return w
}

// Setup initializes rendering functions for the Window object using the provided IRender instance.
func (w *Window) Setup(r api.IRender) error {
	w.renderPrepareFn = r.RenderPrepare
	w.renderAdvanceFn = r.RenderAdvance
	w.renderStartFn = r.RenderStart
	w.playerMouseMoveFn = r.RenderPlayerMouseMove
	w.playerMovesFn = r.RenderPlayerMoves
	w.playerThrowFn = r.RenderPlayerThrow
	w.playerFireFn = r.RenderPlayerFire
	w.playerUseFn = r.RenderPlayerUse
	w.playerDuckingToggleFn = r.RenderPlayerDuckingToggle
	w.playerJumpFn = r.RenderPlayerJump
	w.toggleShadowsFn = r.RenderToggleShadows
	w.toggleBoundingBoxDebugFn = r.RenderToggleBoundingBoxDebug
	w.enableClearFn = r.RenderEnableClear
	w.decreaseFlashFactorFn = r.RenderDecreaseFlashFactor
	w.increaseFlashFactorFn = r.RenderIncreaseFlashFactor
	w.toggleArmFn = r.RenderToggleArm
	w.toggleSniperFn = r.RenderToggleSniper
	w.enterVehicleFn = r.RenderEnterVehicle
	w.exitVehicleFn = r.RenderExitVehicle
	w.vehicleControlsFn = r.RenderVehicleControls
	return nil
}

// Start initializes and begins the primary execution loop for the window's main thread.
func (w *Window) Start() {
	err := glfw.Init()
	if err != nil {
		panic(errors.New("failed to initialize glfw"))
	}
	//async Run
	done := make(chan bool)
	go func() {
		w.doRun()
		done <- true
	}()

	w.th.Start(done)
	glfw.Terminate()
}

// Destroy gracefully shuts down and releases any resources held by the window object.
func (w *Window) Destroy() {
	w.th.Call(func() {
		w.window.Destroy()
	})
}

// ClipboardText retrieves the current text content from the system clipboard associated with the window.
func (w *Window) ClipboardText() string {
	return w.window.GetClipboardString()
}

// SetClipboardText sets the system clipboard to the specified text.
func (w *Window) SetClipboardText(text string) {
	w.window.SetClipboardString(text)
}

// SetClosed sets the closed state of the window to the specified value, triggering the window's close behavior if true.
func (w *Window) SetClosed(closed bool) {
	w.th.Call(func() {
		w.window.SetShouldClose(closed)
	})
}

// Closed checks if the window should be closed and returns a boolean value indicating its state.
func (w *Window) Closed() bool {
	var closed bool
	w.th.Call(func() {
		closed = w.window.ShouldClose()
	})
	return closed
}

// SetTitle sets the window's title to the specified string.
func (w *Window) SetTitle(title string) {
	w.th.Call(func() {
		w.window.SetTitle(title)
	})
}

// SetBounds updates the window's bounding rectangle and resizes it to match the specified dimensions.
func (w *Window) SetBounds(bounds Rect) {
	w.bounds = bounds
	w.th.Call(func() {
		_, _, width, height := bounds.Bounds()
		w.window.SetSize(int(width), int(height))
	})
}

// SetPos sets the position of the window to the specified coordinates (X, Y) using a thread-safe call.
func (w *Window) SetPos(pos XY) {
	w.th.Call(func() {
		left, top := int(pos.X), int(pos.Y)
		w.window.SetPos(left, top)
	})
}

// GetPos returns the current position of the window as an XY coordinate in screen space.
func (w *Window) GetPos() XY {
	var v XY
	w.th.Call(func() {
		x, y := w.window.GetPos()
		v = MakeVec(float64(x), float64(y))
	})
	return v
}

// Bounds retrieves the rectangular boundaries of the window.
func (w *Window) Bounds() Rect {
	return w.bounds
}

// setFullscreen sets the window to fullscreen mode on the specified monitor. Stores current position and size for restoration.
func (w *Window) setFullscreen(monitor *Monitor) {
	w.th.Call(func() {
		w.restore.xPos, w.restore.yPos = w.window.GetPos()
		w.restore.width, w.restore.height = w.window.GetSize()
		mode := monitor.monitor.GetVideoMode()
		w.window.SetMonitor(
			monitor.monitor,
			0,
			0,
			mode.Width,
			mode.Height,
			mode.RefreshRate,
		)
	})
}

// setWindowed transitions the window to windowed mode using the previously stored position and dimensions.
func (w *Window) setWindowed() {
	w.th.Call(func() {
		w.window.SetMonitor(
			nil,
			w.restore.xPos,
			w.restore.yPos,
			w.restore.width,
			w.restore.height,
			0,
		)
	})
}

// SetMonitor changes the window's monitor to enable fullscreen or windowed mode based on the provided monitor parameter.
func (w *Window) SetMonitor(monitor *Monitor) {
	if w.Monitor() != monitor {
		if monitor != nil {
			w.setFullscreen(monitor)
		} else {
			w.setWindowed()
		}
	}
}

// Monitor returns the monitor associated with the window or nil if no monitor is found.
func (w *Window) Monitor() *Monitor {
	var monitor *glfw.Monitor
	w.th.Call(func() {
		monitor = w.window.GetMonitor()
	})
	if monitor == nil {
		return nil
	}
	return &Monitor{
		monitor: monitor,
	}
}

// Focused checks if the window currently has input focus and returns true if focused, otherwise false.
func (w *Window) Focused() bool {
	var focused bool
	w.th.Call(func() {
		focused = w.window.GetAttrib(glfw.Focused) == glfw.True
	})
	return focused
}

// SetVSync enables or disables vertical synchronization (VSync) for the window.
func (w *Window) SetVSync(vsync bool) {
	if vsync {
		w.vsync = 1
	} else {
		w.vsync = 0
	}
	if w.window != nil {
		w.th.Call(func() {
			w.begin()
			glfw.SwapInterval(w.vsync)
		})
	}
}

// VSync returns the current vertical synchronization (VSync) setting for the window.
func (w *Window) VSync() bool {
	return w.vsync == 1
}

// SetCursorVisible sets the visibility of the cursor for the current window based on the provided boolean value.
func (w *Window) SetCursorVisible(visible bool) {
	w.cursorVisible = visible
	w.th.Call(func() {
		if visible {
			w.window.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
		} else {
			w.window.SetInputMode(glfw.CursorMode, glfw.CursorHidden)
		}
	})
}

// SetCursorDisabled disables the mouse cursor and sets it to "disabled" mode, typically used for first-person camera controls.
func (w *Window) SetCursorDisabled() {
	w.cursorVisible = false
	w.th.Call(func() {
		w.window.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
	})
}

// CursorVisible returns a boolean indicating whether the cursor is currently visible in the window.
func (w *Window) CursorVisible() bool {
	return w.cursorVisible
}

// Begin activates the context for the current window to prepare for rendering operations.
func (w *Window) Begin() {
	w.begin()
}

// GetFramebufferSize retrieves the width and height of the framebuffer in pixels.
func (w *Window) GetFramebufferSize() (int, int) {
	framebufferWidth, framebufferHeight := w.window.GetFramebufferSize()
	return framebufferWidth, framebufferHeight
}

// begin sets the current OpenGL context to the window if it is not already active.
func (w *Window) begin() {
	if _currWin != w {
		w.window.MakeContextCurrent()
		_currWin = w
	}
}

// end finalizes the current operation or state for the Window instance.
func (w *Window) end() {
	// nothing, really
}

// Show makes the window visible on the screen, ensuring the operation runs on the appropriate thread.
func (w *Window) Show() {
	w.th.Call(func() {
		w.window.Show()
	})
}

// Clipboard retrieves the current text content of the system clipboard and returns it as a string.
func (w *Window) Clipboard() string {
	var clipboard string
	w.th.Call(func() {
		clipboard = w.window.GetClipboardString()
	})
	return clipboard
}

// SetClipboard sets the string content of the system clipboard.
func (w *Window) SetClipboard(str string) {
	w.th.Call(func() {
		w.window.SetClipboardString(str)
	})
}

// initInput initializes input handling by setting up GLFW input callbacks for mouse, keyboard, cursor, scroll, and character events.
func (w *Window) initInput() {
	w.th.Call(func() {
		w.window.SetMouseButtonCallback(func(_ *glfw.Window, button glfw.MouseButton, action glfw.Action, mod glfw.ModifierKey) {
			switch action {
			case glfw.Press:
				w.input.PressButton(Button(button))
			case glfw.Release:
				w.input.ReleaseButton(Button(button))
			}
		})

		w.window.SetKeyCallback(func(_ *glfw.Window, key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
			if key == glfw.KeyUnknown {
				return
			}
			switch action {
			case glfw.Press:
				w.input.PressButton(Button(key))
			case glfw.Release:
				w.input.ReleaseButton(Button(key))
			case glfw.Repeat:
				w.input.RepeatButton(Button(key))
			}
		})

		//TODO cursorInsideWindow
		//w.cursorInsideWindow
		//x, y := w.window.GetCursorPos()
		//w.window.GetPos()
		//w.window.GetSize()

		w.window.SetCursorEnterCallback(func(_ *glfw.Window, entered bool) {
			w.cursorInsideWindow = entered
		})

		w.window.SetCursorPosCallback(func(_ *glfw.Window, x, y float64) {
			w.input.SetMouse(x+w.bounds.Min.X, (w.bounds.H()-y)+w.bounds.Min.Y)
		})

		w.window.SetScrollCallback(func(_ *glfw.Window, xOff, yOff float64) {
			w.input.SetScroll(xOff, yOff)
		})

		w.window.SetCharCallback(func(_ *glfw.Window, r rune) {
			//w.tempInp.typed += string(r)
		})
	})
}

// doPrepare initializes and configures the GLFW window based on the provided configuration settings.
func (w *Window) doPrepare() error {
	bool2int := map[bool]int{true: glfw.True, false: glfw.False}

	if !w.cfg.CheckSampleMSAA() {
		return fmt.Errorf("invalid value '%v' for SamplesMSAA", w.cfg.SamplesMSAA)
	}

	w.bounds = w.cfg.Bounds

	err := w.th.CallErr(func() error {
		var err error
		glfw.WindowHint(glfw.ContextVersionMajor, 3)
		glfw.WindowHint(glfw.ContextVersionMinor, 3)
		glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
		glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)
		glfw.WindowHint(glfw.Resizable, bool2int[w.cfg.Resizable])
		glfw.WindowHint(glfw.Decorated, bool2int[!w.cfg.Undecorated])
		glfw.WindowHint(glfw.Floating, bool2int[w.cfg.AlwaysOnTop])
		glfw.WindowHint(glfw.AutoIconify, bool2int[!w.cfg.NoIconify])
		glfw.WindowHint(glfw.TransparentFramebuffer, bool2int[w.cfg.TransparentFramebuffer])
		glfw.WindowHint(glfw.Maximized, bool2int[w.cfg.Maximized])
		glfw.WindowHint(glfw.Visible, bool2int[!w.cfg.Invisible])
		glfw.WindowHint(glfw.Samples, w.cfg.SamplesMSAA)
		if w.cfg.Position.X != 0 || w.cfg.Position.Y != 0 {
			glfw.WindowHint(glfw.Visible, glfw.False)
		}
		var share *glfw.Window
		if _currWin != nil {
			share = _currWin.window
		}
		_, _, width, height := w.cfg.Bounds.Bounds()
		w.window, err = glfw.CreateWindow(int(width), int(height), w.cfg.Title, nil, share)
		if err != nil {
			return err
		}
		if w.cfg.Position.X != 0 || w.cfg.Position.Y != 0 {
			w.window.SetPos(int(w.cfg.Position.X), int(w.cfg.Position.Y))
			w.window.Show()
		}
		// enter the OpenGL context
		w.begin()
		if err = w.ctx.Init(); err != nil {
			return err
		}
		w.ctx.Enable(api.BLEND)
		if !w.cfg.DisableScissorTest {
			w.ctx.Enable(api.SCISSOR_TEST)
		}
		w.ctx.BlendEquation(api.FUNC_ADD)
		w.ctx.Enable(api.MULTISAMPLE)
		glfw.SwapInterval(w.vsync)

		w.fbW, w.fbH = w.GetFramebufferSize()

		w.end()

		return nil
	})
	if err != nil {
		return errors.New("creating window failed")
	}

	//if len(cfg.Icon) > 0 {
	//	images := make([]image.Image, len(cfg.Icon))
	//	for i, icon := range cfg.Icon {
	//		pic := NewPictureRGBAFromPicture(icon)
	//		fmt.Println(pic, i)
	//		images[i] = pic.Image()
	//	}
	//	w.th.Call(func() {
	//		w.window.SetIcon(images)
	//	})
	//}

	w.SetVSync(w.cfg.VSync)

	w.initInput()

	w.SetMonitor(w.cfg.Monitor)

	runtime.SetFinalizer(w, (*Window).Destroy)

	return nil
}

// doRun executes the main loop, updating input, handling user interactions, and rendering frames until the window is closed.
func (w *Window) doRun() {
	if err := w.doPrepare(); err != nil {
		panic(err)
	}

	if err := w.th.CallErr(func() error {
		return w.renderPrepareFn()
	}); err != nil {
		panic(err)
	}
	fbW, fbH := w.fbW, w.fbH
	var winW, winH int
	refreshCounter := 0
	targetCycleDuration := time.Second / time.Duration(w.cfg.Fps)
	maxDelta := 250 * time.Millisecond

	lastTime := time.Now()

	// Temporary timing instrumentation (GODOOM_TIMING=1): per-second stats on
	// stderr about dispatched frames, wall delta handed to the engine, time
	// spent inside the render-thread Call (physics + render + swap), and the
	// engine's fixed-substep counters.
	timing := os.Getenv("GODOOM_TIMING") == "1"
	var (
		tDispatch int
		tFrames   int
		tDeltaSum time.Duration
		tCallSum  time.Duration
		//tReport   = time.Now()
		//tLastSub   int64
		//tLastSim   int64
		//tLastClamp int64
		//tLastDrop  int64
	)

	mouseConnected := true
	// Check window-closed status at most once per ~4 frames to avoid a
	// synchronous th.Call per loop iteration (each Call is a channel handshake
	// that costs ~0.1ms, and the loop may run thousands of times per second
	// when the rate limiter is removed).
	closedCheckCounter := 0
	closedRequested := false
	for !closedRequested {
		// Re-check closed status every 4 iterations (~60Hz loop -> every 66ms).
		// The first iteration always checks so an immediately-closed window exits
		// at once.
		if closedCheckCounter == 0 {
			closedRequested = w.Closed()
			if closedRequested {
				break
			}
		}
		closedCheckCounter = (closedCheckCounter + 1) & 3

		now := time.Now()
		delta := min(max(now.Sub(lastTime), 0), maxDelta)
		// Frame pacing: sleep until the next frame boundary if we're running
		// faster than the target FPS. The old limiter was capped at ~57fps not
		// by the sleep itself but by the synchronous w.Closed() th.Call that ran
		// on EVERY iteration (each Call is a channel handshake costing ~0.1ms,
		// and with the sleep removed the loop ran thousands of times per second).
		// That check is now throttled to once per 4 iterations above, so a
		// short sleep here is cheap and keeps CPU usage near zero while idle.
		if delta < targetCycleDuration {
			time.Sleep(targetCycleDuration - delta)
			continue
		}
		lastTime = now

		if timing {
			tDispatch++
			tDeltaSum += delta
		}

		// Pass the real elapsed wall time to the engine. The engine owns the
		// fixed-timestep accumulator and runs the appropriate number of fixed
		// physics substeps (clamped by MaxSubSteps) so the simulation is
		// decoupled from the render frame rate. No separate accumulator here:
		// the engine's internal accumulator is the single source of truth, which
		// avoids a double-accumulator bug where leftover time from the loop and
		// from the engine compound and cause an ever-increasing substep count.
		frameDelta := delta

		w.input.Update()

		if mouseConnected && w.cursorInsideWindow {
			if distX, distY, moved := w.input.GetMouseDist(); moved {
				w.playerMouseMoveFn(distX, distY)
			}
		}

		var up, down, left, right bool

		if _, scrollY, hasScroll := w.input.GetScroll(); hasScroll {
			if scrollY > 0 {
				up = true
			} else {
				down = true
			}
		}

		var impulse = w.player.Impulse

		for v := range w.input.keysPressed {
			present := w.input.ConsumePressedButton(v)
			switch v {
			case KeyEscape:
				return
			case KeyW, KeyUp:
				up = true
			case KeyS, KeyDown:
				down = true
				impulse *= 0.5
			case KeyLeft, KeyA:
				left = true
			case KeyRight, KeyD:
				right = true
			case KeyL:
				w.increaseFlashFactorFn()
			case KeyK:
				w.decreaseFlashFactorFn()
			case KeyLeftShift, KeyRightShift:
				impulse *= 1.4
			case KeyT:
				if present {
					w.toggleArmFn()
				}
			case KeyY:
				if present {
					w.toggleSniperFn()
				}
			case KeyO:
				if present {
					w.playerThrowFn()
				}
			case KeyP:
				if present {
					w.playerDuckingToggleFn()
				}
			case KeyC:
				if present {
					w.enableClearFn()
				}
			case KeyTab, MouseButton2:
				//if present {
				//TEST JUMP
				w.playerJumpFn(true)
				//}
			case KeySpace, MouseButton1:
				if present {
					w.playerFireFn()
				}
			case KeyE:
				if present {
					w.playerUseFn()
				}
			case KeyM:
				if present {
					mouseConnected = !mouseConnected
				}
			case KeyN:
				if present {
					w.toggleShadowsFn()
				}
			case KeyZ:
				if present {
					w.toggleBoundingBoxDebugFn()
				}
			case KeyV:
				if present {
					w.enterVehicleFn()
				}
			case KeyB:
				if present {
					w.exitVehicleFn()
				}
			}
		}

		w.playerMovesFn(impulse, up, down, left, right)

		// Vehicle controls: map WASD/arrow keys to throttle/brake/steer.
		// Use IsKeyDown for continuous state (not keysPressed which is one-shot).
		var throttle, brake, steer float64
		var handbrake bool

		if w.input.IsKeyDown(KeyW) || w.input.IsKeyDown(KeyUp) {
			throttle = 1.0
		}
		if w.input.IsKeyDown(KeyS) || w.input.IsKeyDown(KeyDown) {
			brake = 1.0
		}
		if w.input.IsKeyDown(KeyA) || w.input.IsKeyDown(KeyLeft) {
			steer = 1.0
		}
		if w.input.IsKeyDown(KeyD) || w.input.IsKeyDown(KeyRight) {
			steer = -1.0
		}
		// Handbrake on Space.
		if w.input.IsKeyDown(KeySpace) {
			handbrake = true
		}

		w.vehicleControlsFn(throttle, brake, steer, handbrake)

		callStart := time.Now()
		w.th.Call(func() {
			glfw.PollEvents()
			w.begin()
			if refreshCounter >= 60 || winW == 0 || winH == 0 {
				winW, winH = w.GetFramebufferSize()
				refreshCounter = 0
			}
			w.renderAdvanceFn(frameDelta)
			w.renderStartFn(fbW, fbH, winW, winH)
			w.window.SwapBuffers()
			refreshCounter++
		})
		if timing {
			tFrames++
			tCallSum += time.Since(callStart)
			//if now.Sub(tReport) >= time.Second {
			//wall := now.Sub(tReport)
			//sub, sim, _, clamped, dropped := engine.DebugTimestepCounters()
			//dSub := sub - tLastSub
			//dSim := sim - tLastSim
			//dClamp := clamped - tLastClamp
			//dDrop := dropped - tLastDrop
			//tLastSub, tLastSim = sub, sim
			//tLastClamp, tLastDrop = clamped, dropped
			//avgDelta := 0.0
			//avgCall := 0.0
			//if tFrames > 0 {
			//avgDelta = float64(tDeltaSum.Microseconds()) / float64(tFrames) / 1000.0
			//avgCall = float64(tCallSum.Microseconds()) / float64(tFrames) / 1000.0
			//}
			//_, _ = fmt.Fprintf(os.Stderr, "[timing] wall=%dms dispatch=%d frames=%d avgDelta=%.1fms call=%.1fms substeps=%d simRatio=%.2f clamped=%d droppedNs=%d\n",
			//	wall.Milliseconds(), tDispatch, tFrames, avgDelta, avgCall,
			//	dSub, float64(dSim)/float64(wall.Nanoseconds()), dClamp, dDrop)
			//		tReport = now
			//	tDispatch, tFrames, tDeltaSum, tCallSum = 0, 0, 0, 0
			//}
		}
	}
}

// MouseScroll returns the accumulated mouse scroll offset as an XY vector.
//func (w *Window) MouseScroll() (float64, float64) {
//	return w.input.GetScroll()
//}

// Typed returns the current string input typed by the user in the window.
//func (w *Window) Typed() string {
//	return w.currInp.typed
//}

// Repeated checks if the given button is currently being held in a repeated state.
//func (w *Window) Repeated(button Button) bool {
//	return w.currInp.repeat[button]
//}

/*
// SetMousePosition sets the mouse position within the window bounds based on the provided XY coordinates.
func (w *Window) SetMousePosition(v XY) {
	w.th.Call(func() {
		if (v.X >= 0 && v.X <= w.bounds.W()) &&
			(v.Y >= 0 && v.Y <= w.bounds.H()) {
			w.window.SetCursorPos(v.X+w.bounds.Min.X, (w.bounds.H()-v.Y)+w.bounds.Min.Y)
			w.input.SetMouse(v)
			//w.input.SetCurrentMouse(v)
			//w.input.SetPreviousMouse(v)
			//w.prevInp.mouse = v
			//w.currInp.mouse = v
			//w.tempInp.mouse = v
		}
	})
}

*/
