package vehicle

import (
	"math"
)

// EulerFromQuaternion converts a quaternion (x, y, z, w) to Euler angles (yaw, pitch, roll) in radians.
// This is a ZYX convention (yaw around Z, pitch around Y, roll around X).
func EulerFromQuaternion(x, y, z, w float64) (yaw, pitch, roll float64) {
	// Roll (x-axis rotation).
	sinRollCosRoll := 2 * (w*x + y*z)
	cosRollCosRoll := 1 - 2*(x*x+y*y)
	cosRoll := math.Sqrt(cosRollCosRoll)

	if cosRoll > 0.001 { // Avoid division by zero.
		roll = math.Atan2(sinRollCosRoll, cosRollCosRoll)

		// Pitch (y-axis rotation).
		sinPitch := 2 * (w*y - z*x)
		if sinPitch >= 1.0 {
			pitch = math.Pi / 2
		} else if sinPitch <= -1.0 {
			pitch = -math.Pi / 2
		} else {
			pitch = math.Asin(sinPitch)
		}

		// Yaw (z-axis rotation).
		sinYawCosYaw := 2 * (w*z + x*y)
		cosYawCosYaw := 1 - 2*(y*y+z*z)
		yaw = math.Atan2(sinYawCosYaw, cosYawCosYaw)
	} else {
		// Gimbal lock: pitch is ±π/2.
		sinPitch := 2 * (w*y - z*x)
		if sinPitch >= 1.0 {
			pitch = math.Pi / 2
		} else {
			pitch = -math.Pi / 2
		}
		roll = 0
		yaw = -2 * math.Atan2(z, w)
	}

	return yaw, pitch, roll
}