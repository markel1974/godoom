//go:build js && wasm

package web

import (
	"strconv"
	"syscall/js"
	"time"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/renderers/open_gl/api"
)

// XY represents a 2D point or vector with X and Y coordinates as float64 values.
type XY struct {
	X float64
	Y float64
}

// Rect represents a rectangle defined by its top-left corner (X, Y) and its dimensions (W, H).
type Rect struct {
	X float64
	Y float64
	W float64
	H float64
}

// Button represents an input device button or key, such as a keyboard key or mouse button.
type Button int

// Button constants mirroring the desktop API
const (
	KeyEscape     = Button(256)
	KeyW          = Button(87)
	KeyS          = Button(83)
	KeyA          = Button(65)
	KeyD          = Button(68)
	KeyE          = Button(69)
	KeyLeftShift  = Button(340)
	KeyRightShift = Button(344)
	KeyUp         = Button(265)
	KeyDown       = Button(264)
	KeyLeft       = Button(263)
	KeyRight      = Button(262)
	KeyL          = Button(76)
	KeyK          = Button(75)
	KeyO          = Button(79)
	KeyP          = Button(80)
	KeyT          = Button(84)
	KeyY          = Button(89)
	KeyC          = Button(67)
	KeyTab        = Button(258)
	KeySpace      = Button(32)
	KeyM          = Button(77)
	KeyN          = Button(78)
	MouseButton1  = Button(0)
	MouseButton2  = Button(1)
)

var codeToButton = map[string]Button{
	"Escape":     KeyEscape,
	"KeyW":       KeyW,
	"KeyS":       KeyS,
	"KeyA":       KeyA,
	"KeyD":       KeyD,
	"KeyE":       KeyE,
	"ArrowUp":    KeyUp,
	"ArrowDown":  KeyDown,
	"ArrowLeft":  KeyLeft,
	"ArrowRight": KeyRight,
	"KeyL":       KeyL,
	"KeyK":       KeyK,
	"KeyO":       KeyO,
	"KeyP":       KeyP,
	"KeyC":       KeyC,
	"KeyT":       KeyT,
	"KeyY":       KeyY,
	"Tab":        KeyTab,
	"Space":      KeySpace,
	"KeyM":       KeyM,
	"KeyN":       KeyN,
	"ShiftLeft":  KeyLeftShift,
	"ShiftRight": KeyRightShift,
}

// Window represents a browser-based rendering window using WebGL for graphics rendering. It includes input handling capabilities.
type Window struct {
	canvas js.Value
	gl     js.Value
	cfg    WindowConfig
	player *config.Player
	closed bool
	width  int
	height int

	keysDown     map[Button]bool
	keysPressed  map[Button]bool
	keysReleased map[Button]bool

	intensity             float64
	mouseX                float64
	mouseY                float64
	prevMouseX            float64
	prevMouseY            float64
	scrollX               float64
	scrollY               float64
	renderPrepareFn       func() error
	renderAdvanceFn       func(time.Duration)
	renderStartFn         func(int, int, int, int)
	playerMouseMoveFn     func(float64, float64)
	playerMovesFn         func(float64, bool, bool, bool, bool)
	playerThrowFn         func()
	playerFireFn          func()
	playerUseFn           func()
	playerDuckingToggleFn func()
	playerJumpFn          func(multi bool)
	toggleShadowsFn       func()
	enableClearFn         func()
	decreaseFlashFactorFn func()
	increaseFlashFactorFn func()
	renderToggleArmFn     func()
	renderToggleSniperFn  func()
}

// NewGLWindow creates a new OpenGL window with the specified configuration and initializes WebGL2 context.
func NewGLWindow(ctx *Context, cfg WindowConfig, player *config.Player) *Window {
	doc := js.Global().Get("document")
	canvas := doc.Call("getElementById", "canvas")
	if canvas.IsUndefined() || canvas.IsNull() {
		canvas = doc.Call("createElement", "canvas")
		canvas.Set("id", "canvas")
		doc.Get("body").Call("appendChild", canvas)
	}

	canvas.Set("width", cfg.Width)
	canvas.Set("height", cfg.Height)

	// WebGL2 initialization
	glArgs := js.Global().Get("Object").New()
	glArgs.Set("alpha", false)
	glArgs.Set("antialias", false)
	glArgs.Set("depth", true)
	glArgs.Set("stencil", true)
	glArgs.Set("powerPreference", "high-performance")
	//glArgs.Set("desynchronized", true)

	gl := canvas.Call("getContext", "webgl2", glArgs)

	// Enable extensions
	gl.Call("getExtension", "EXT_color_buffer_float")
	gl.Call("getExtension", "OES_texture_float_linear")
	gl.Call("getExtension", "EXT_color_buffer_half_float")

	w := &Window{
		canvas:       canvas,
		gl:           gl,
		cfg:          cfg,
		width:        cfg.Width,
		height:       cfg.Height,
		player:       player,
		keysDown:     make(map[Button]bool),
		keysPressed:  make(map[Button]bool),
		keysReleased: make(map[Button]bool),
		intensity:    1.0,
	}

	w.bindEvents()

	ctx.gl = gl
	return w
}

// bindEvents binds event listeners for key and mouse events, updating internal state based on user interactions.
func (w *Window) bindEvents() {
	js.Global().Set("onkeydown", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		code := e.Get("code").String()
		if intensityVal := e.Get("intensity"); !intensityVal.IsUndefined() && !intensityVal.IsNull() {
			if intensityVal.Type() == js.TypeNumber {
				w.intensity = intensityVal.Float()
			} else if s := intensityVal.String(); s != "" {
				if f, err := strconv.ParseFloat(s, 64); err == nil {
					w.intensity = f
				}
			}
		}
		if btn, ok := codeToButton[code]; ok {
			if !w.keysDown[btn] {
				w.keysPressed[btn] = true
			}
			w.keysDown[btn] = true
		}
		return nil
	}))

	js.Global().Set("onkeyup", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		code := e.Get("code").String()
		if btn, ok := codeToButton[code]; ok {
			w.keysDown[btn] = false
			w.keysReleased[btn] = true
		}
		allUp := true
		for _, down := range w.keysDown {
			if down {
				allUp = false
				break
			}
		}
		if allUp {
			w.intensity = 1.0
		}
		return nil
	}))

	w.canvas.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		w.canvas.Call("requestPointerLock")
		return nil
	}))

	js.Global().Set("mouseTracker", js.Global().Get("Object").New())
	js.Global().Get("mouseTracker").Set("x", 0)
	js.Global().Get("mouseTracker").Set("y", 0)
	js.Global().Get("window").Call("eval", `
		window.gameMouseTracker = { x: 0, y: 0 };
		document.getElementById('canvas').onmousemove = function(e) {
			if (e.movementX !== undefined) {
				window.gameMouseTracker.x += e.movementX;
				window.gameMouseTracker.y -= e.movementY;
			} else {
				window.gameMouseTracker.x = e.clientX;
				window.gameMouseTracker.y = e.clientY;
			}
		};
	`)

	w.canvas.Set("onmousedown", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		btnIdx := e.Get("button").Int()
		btn := MouseButton1
		if btnIdx == 2 {
			btn = MouseButton2
		}
		if !w.keysDown[btn] {
			w.keysPressed[btn] = true
		}
		w.keysDown[btn] = true
		return nil
	}))

	w.canvas.Set("onmouseup", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		btnIdx := e.Get("button").Int()
		btn := MouseButton1
		if btnIdx == 2 {
			btn = MouseButton2
		}
		w.keysDown[btn] = false
		w.keysReleased[btn] = true
		return nil
	}))

	w.canvas.Set("oncontextmenu", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		args[0].Call("preventDefault")
		return nil
	}))

	w.canvas.Set("onwheel", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		w.scrollX += e.Get("deltaX").Float()
		w.scrollY += e.Get("deltaY").Float()
		return nil
	}))
}

// Begin resets the scroll offsets (scrollX and scrollY) of the window to zero.
func (w *Window) Begin() {
	w.scrollX = 0
	w.scrollY = 0
}

// UpdateInputAndSwap resets the state of keysPressed and keysReleased maps at the end of each frame.
func (w *Window) UpdateInputAndSwap() {
	// Reset per-frame state
	for k := range w.keysPressed {
		delete(w.keysPressed, k)
	}
	for k := range w.keysReleased {
		delete(w.keysReleased, k)
	}
}

// Closed returns the closed state of the window as a boolean.
func (w *Window) Closed() bool {
	return w.closed
}

// SetClosed sets the closed state of the Window. Use true to mark the window as closed, false to mark it as open.
func (w *Window) SetClosed(closed bool) {
	w.closed = closed
}

// GetFramebufferSize returns the width and height of the window's framebuffer in pixels.
func (w *Window) GetFramebufferSize() (int, int) {
	return w.width, w.height
}

// Pressed checks if the specified button is currently held down and returns true if it is, otherwise false.
func (w *Window) Pressed(button Button) bool {
	return w.keysDown[button]
}

// JustPressed checks if the specified button was pressed during the current frame and returns true if it was.
func (w *Window) JustPressed(button Button) bool {
	return w.keysPressed[button]
}

// MousePosition returns the current mouse cursor position relative to the window as an XY struct.
func (w *Window) MousePosition() XY {
	return XY{X: w.mouseX, Y: w.mouseY}
}

// Destroy marks the window as closed, releasing its associated resources and flagging it for cleanup.
func (w *Window) Destroy() {
	w.closed = true
}

// SetTitle sets the title of the window to the specified string.
func (w *Window) SetTitle(title string) {}

// SetCursorVisible sets the visibility of the cursor. Pass true to make it visible, false to hide it.
func (w *Window) SetCursorVisible(v bool) {}

// SetCursorDisabled disables the cursor, typically used for capturing mouse input in games or applications.
func (w *Window) SetCursorDisabled() {}

// MouseScroll returns the current mouse scroll offset as an XY struct containing horizontal (X) and vertical (Y) values.
func (w *Window) MouseScroll() XY { return XY{X: w.scrollX, Y: w.scrollY} }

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
	w.enableClearFn = r.RenderEnableClear
	w.decreaseFlashFactorFn = r.RenderDecreaseFlashFactor
	w.increaseFlashFactorFn = r.RenderIncreaseFlashFactor
	w.renderToggleArmFn = r.RenderToggleArm
	w.renderToggleSniperFn = r.RenderToggleSniper
	return nil
}

// Start begins the main loop via requestAnimationFrame.
func (w *Window) Start() {
	if err := w.renderPrepareFn(); err != nil {
		panic(err)
	}
	reqAnimFrame := js.Global().Get("requestAnimationFrame")
	getCanvasWidth := js.Global().Call("eval", `(function(c) { return c.width; })`)
	getCanvasHeight := js.Global().Call("eval", `(function(c) { return c.height; })`)
	getNow := js.Global().Call("eval", `(function() { return performance.now(); })`)
	tracker := js.Global().Get("window").Get("gameMouseTracker")
	targetFrameDuration := 1000.0 / float64(w.cfg.Fps) // ms

	var lastTime float64

	var renderFrame js.Func
	renderFrame = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		now := getNow.Invoke().Float()
		if lastTime == 0 {
			lastTime = now
		}
		delta := now - lastTime
		if delta < 0 {
			delta = 0
		}
		if delta > 250.0 {
			delta = 250.0
		}
		// Rate limit: skip this rAF callback if the real elapsed time since the
		// last processed frame is below the target frame duration. The engine's
		// own fixed-timestep accumulator (inside ComputeWithDelta) handles the
		// actual number of physics substeps; the loop simply ensures we do not
		// spin faster than the target FPS. Note: lastTime is NOT updated here
		// so that the delta accumulates across skipped callbacks until a full
		// target frame duration has elapsed.
		if delta < targetFrameDuration {
			// browser equivalent of time.Sleep + continue
			if !w.Closed() {
				reqAnimFrame.Invoke(renderFrame)
			} else {
				renderFrame.Release()
			}
			return nil
		}
		// Update lastTime only when a frame is actually processed, so the
		// delta handed to the engine covers exactly the time since the last
		// processed frame.
		lastTime = now
		// Pass the real elapsed wall time to the engine. The engine owns the
		// fixed-timestep accumulator and runs the appropriate number of fixed
		// physics substeps (clamped by MaxSubSteps). No separate accumulator
		// here: the engine's internal accumulator is the single source of truth,
		// avoiding a double-accumulator bug where leftover time compounds.
		frameDelta := time.Duration(delta) * time.Millisecond
		w.Begin()
		w.mouseX += tracker.Get("x").Float()
		w.mouseY += tracker.Get("y").Float()
		tracker.Set("x", 0)
		tracker.Set("y", 0)
		if w.mouseX != w.prevMouseX || w.mouseY != w.prevMouseY {
			w.playerMouseMoveFn(w.mouseX-w.prevMouseX, w.mouseY-w.prevMouseY)
			w.prevMouseX = w.mouseX
			w.prevMouseY = w.mouseY
		}
		canvasWidth := getCanvasWidth.Invoke(w.canvas).Int()
		canvasHeight := getCanvasHeight.Invoke(w.canvas).Int()
		var up, down, left, right bool
		if w.scrollX != 0 || w.scrollY != 0 {
			if w.scrollY < 0 {
				up = true
			} else if w.scrollY > 0 {
				down = true
			}
		}
		impulse := w.player.Impulse
		if w.intensity > 0 {
			impulse *= w.intensity
		}
		for v, isDown := range w.keysDown {
			if !isDown {
				continue
			}
			switch v {
			case KeyW, KeyUp:
				up = true
			case KeyS, KeyDown:
				down = true
				impulse *= 0.5
			case KeyA, KeyLeft:
				left = true
			case KeyD, KeyRight:
				right = true
			case KeyL:
				w.increaseFlashFactorFn()
			case KeyK:
				w.decreaseFlashFactorFn()
			case KeySpace:
				w.playerJumpFn(true)
			case KeyLeftShift, KeyRightShift:
				impulse *= 1.4
			}
		}

		w.playerMovesFn(impulse, up, down, left, right)

		if w.JustPressed(KeyO) {
			w.playerThrowFn()
		}
		if w.JustPressed(KeyP) {
			w.playerDuckingToggleFn()
		}
		if w.JustPressed(KeyC) {
			w.enableClearFn()
		}
		//if w.JustPressed(KeySpace) || w.Pressed(MouseButton2) {
		//	w.playerJumpFn(true)
		//}
		if w.JustPressed(KeyTab) || w.Pressed(MouseButton1) {
			w.playerFireFn()
		}
		if w.JustPressed(KeyE) {
			w.playerUseFn()
		}
		if w.JustPressed(KeyN) {
			w.toggleShadowsFn()
		}
		if w.JustPressed(KeyT) {
			w.renderToggleArmFn()
		}
		if w.JustPressed(KeyY) {
			w.renderToggleSniperFn()
		}

		w.UpdateInputAndSwap()

		w.renderAdvanceFn(frameDelta)

		w.renderStartFn(w.width, w.height, canvasWidth, canvasHeight)

		if !w.Closed() {
			reqAnimFrame.Invoke(renderFrame)
		} else {
			renderFrame.Release()
		}
		return nil
	})

	reqAnimFrame.Invoke(renderFrame)
}
