package engine

import (
	"math"

	"github.com/markel1974/godoom/mr_tech/geometry"
)

// CameraMode specifies the operational behavior of the camera controller.
type CameraMode int

const (
	// CameraModeFirstPerson positions the camera exactly at the entity's visual eye coordinate.
	CameraModeFirstPerson CameraMode = iota
	// CameraModeThirdPerson orbits behind the character (over-the-shoulder) with anti-clip raycasting.
	CameraModeThirdPerson
	// CameraModeVehicle follows behind a vehicle chassis with inertia, speed-stretch, and anti-clip.
	CameraModeVehicle
)

// SpringLimbConfig holds all tuning parameters for camera distance, offsets, lag, and clipping margins.
type SpringLimbConfig struct {
	Mode                  CameraMode
	TargetArmLength       float64      // Rest distance behind the target
	MinArmLength          float64      // Minimum distance to shrink to when obstructed by walls
	ProbeMargin           float64      // Safety margin away from hit triangle surface
	TargetOffset          geometry.XYZ // World/local offset from the target origin (e.g. eye height)
	SocketOffset          geometry.XYZ // Camera offset relative to orientation (e.g. over right shoulder)
	PositionLagSpeed      float64      // Exponential decay rate for position smoothing (0 = instant)
	RotationLagSpeed      float64      // Exponential decay rate for yaw/pitch smoothing (0 = instant)
	SpeedStretchFactor    float64      // Extra arm length added per unit of forward vehicle speed
	YawOffset             float64      // Static yaw offset in radians (e.g. math.Pi for front showcase camera)
	PitchOffset           float64      // Static pitch bias in radians added to target pitch (e.g. top-down tilt)
	PitchMin              float64      // Minimum pitch angle in radians (looking down/up clamp)
	PitchMax              float64      // Maximum pitch angle in radians
	ZoomFactor            float64      // Optical projection focal multiplier (<=0 defaults to 1.0x)
	ZoomLagSpeed          float64      // Exponential smoothing rate for zoom transitions (0 = instant)
	MouseSensitivityScale float64      // Mouse input multiplier (<=0 defaults to 1.0x)
}

// DefaultFirstPersonConfig returns a first-person camera config with no arm length, offsets, or lag and standard [-1.5, 1.5] rad pitch limits.
func DefaultFirstPersonConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeFirstPerson,
		TargetArmLength:    0.0,
		MinArmLength:       0.0,
		ProbeMargin:        0.0,
		TargetOffset:       geometry.XYZ{X: 0.0, Y: 0.0, Z: 0.0},
		SocketOffset:       geometry.XYZ{X: 0.0, Y: 0.0, Z: 0.0},
		PositionLagSpeed:   0.0,
		RotationLagSpeed:   0.0,
		SpeedStretchFactor: 0.0,
		PitchMin:           -1.5,
		PitchMax:           1.5,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultSniperConfig returns a precision sniper-scope camera with 4x optical magnification and dampened aim sensitivity.
func DefaultSniperConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:                  CameraModeFirstPerson,
		TargetArmLength:       0.0,
		MinArmLength:          0.0,
		ProbeMargin:           0.0,
		TargetOffset:          geometry.XYZ{X: 0.0, Y: 0.0, Z: 0.0},
		SocketOffset:          geometry.XYZ{X: 0.0, Y: 0.0, Z: 0.0},
		PositionLagSpeed:      0.0,
		RotationLagSpeed:      0.0,
		SpeedStretchFactor:    0.0,
		PitchMin:              -1.5,
		PitchMax:              1.5,
		ZoomFactor:            4.0,
		ZoomLagSpeed:          16.0,
		MouseSensitivityScale: 0.30,
	}
}

// DefaultThirdPersonConfig returns standard over-the-shoulder third-person camera settings.
func DefaultThirdPersonConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    100.0,
		MinArmLength:       15.0,
		ProbeMargin:        5.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 40.0},
		SocketOffset:       geometry.XYZ{X: 12.0, Y: 0, Z: 0.0},
		PositionLagSpeed:   12.0,
		RotationLagSpeed:   10.0,
		SpeedStretchFactor: 0.0,
		PitchMin:           -1.2,
		PitchMax:           1.2,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultVehicleConfig returns standard third-person vehicle chase camera settings.
func DefaultVehicleConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeVehicle,
		TargetArmLength:    220.0,
		MinArmLength:       30.0,
		ProbeMargin:        8.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 35.0},
		SocketOffset:       geometry.XYZ{X: 0, Y: 0, Z: 0.0},
		PositionLagSpeed:   8.0,
		RotationLagSpeed:   6.0,
		SpeedStretchFactor: 0.15,
		PitchMin:           -0.6,
		PitchMax:           0.8,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultOverShoulderConfig returns a tight tactical over-the-shoulder camera suited for narrow corridors and survival-TPS framing.
func DefaultOverShoulderConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    58.0,
		MinArmLength:       10.0,
		ProbeMargin:        4.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 44.0},
		SocketOffset:       geometry.XYZ{X: 15.0, Y: 0, Z: 4.0},
		PositionLagSpeed:   18.0,
		RotationLagSpeed:   18.0,
		SpeedStretchFactor: 0.0,
		PitchMin:           -1.35,
		PitchMax:           1.35,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultWideChaseConfig returns a high-speed arena chase camera with pronounced speed stretch and smooth inertia.
func DefaultWideChaseConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    165.0,
		MinArmLength:       20.0,
		ProbeMargin:        6.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 48.0},
		SocketOffset:       geometry.XYZ{X: 0, Y: 0, Z: 8.0},
		PositionLagSpeed:   7.5,
		RotationLagSpeed:   6.5,
		SpeedStretchFactor: 0.16,
		PitchMin:           -1.1,
		PitchMax:           1.2,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultCinematicLowConfig returns a low left-shoulder heroic camera framing the character silhouette from slightly below.
func DefaultCinematicLowConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    86.0,
		MinArmLength:       15.0,
		ProbeMargin:        5.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 32.0},
		SocketOffset:       geometry.XYZ{X: -14.0, Y: 0, Z: -4.0},
		PositionLagSpeed:   6.5,
		RotationLagSpeed:   7.5,
		SpeedStretchFactor: 0.08,
		PitchOffset:        -0.10,
		PitchMin:           -1.1,
		PitchMax:           1.0,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultTopDownConfig returns an elevated isometric/tactical downward camera with ceiling anti-clip.
func DefaultTopDownConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    195.0,
		MinArmLength:       24.0,
		ProbeMargin:        6.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 36.0},
		SocketOffset:       geometry.XYZ{X: 0, Y: 0, Z: 0.0},
		PositionLagSpeed:   8.5,
		RotationLagSpeed:   10.0,
		SpeedStretchFactor: 0.0,
		PitchOffset:        0.72,
		PitchMin:           0.30,
		PitchMax:           1.25,
		ZoomLagSpeed:       16.0,
	}
}

// DefaultFrontCamConfig returns a reverse hero showcase camera looking back at the player model in motion.
func DefaultFrontCamConfig() *SpringLimbConfig {
	return &SpringLimbConfig{
		Mode:               CameraModeThirdPerson,
		TargetArmLength:    80.0,
		MinArmLength:       16.0,
		ProbeMargin:        5.0,
		TargetOffset:       geometry.XYZ{X: 0, Y: 0, Z: 40.0},
		SocketOffset:       geometry.XYZ{X: -10.0, Y: 0, Z: 2.0},
		PositionLagSpeed:   10.0,
		RotationLagSpeed:   12.0,
		SpeedStretchFactor: 0.0,
		YawOffset:          math.Pi,
		PitchOffset:        0.08,
		PitchMin:           -0.8,
		PitchMax:           0.8,
		ZoomLagSpeed:       16.0,
	}
}
