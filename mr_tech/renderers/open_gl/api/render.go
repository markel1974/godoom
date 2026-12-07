package api

import "time"

type IRender interface {
	RenderPrepare() error

	RenderAdvance(delta time.Duration)

	RenderStart(fbW, fbH, winW, winH int)

	RenderPlayerMouseMove(mouseX float64, mouseY float64)

	RenderPlayerMoves(impulse float64, up bool, down bool, left bool, right bool)

	RenderToggleShadows()

	RenderToggleBoundingBoxDebug()

	RenderEnableClear()

	RenderPlayerThrow()

	RenderPlayerFire()

	RenderPlayerUse()

	RenderPlayerDuckingToggle()

	RenderPlayerJump(multi bool)

	RenderIncreaseFlashFactor()

	RenderDecreaseFlashFactor()

	RenderToggleArm()

	RenderToggleSniper()

	RenderEnterVehicle()

	RenderExitVehicle()

	RenderVehicleControls(throttle float64, brake float64, steer float64, handbrake bool)
}
