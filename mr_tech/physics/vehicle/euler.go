package vehicle

import (
	"math"
)

// EulerFromQuaternion converts a quaternion (x, y, z, w) to Euler angles (yaw, pitch, roll) in radians.
// This is a ZYX convention (yaw around Z, pitch around Y, roll around X).
func EulerFromQuaternion(x, y, z, w float64) (yaw, pitch, roll float64) {
	// Pitch (y-axis rotation); ZYX singularity occurs when |sinPitch| -> 1 (pitch = ±π/2).
	sinPitch := 2 * (w*y - z*x)
	if math.Abs(sinPitch) >= 0.999999 {
		pitch = math.Copysign(math.Pi/2, sinPitch)
		roll = 0
		yaw = 2 * math.Atan2(z, w)
		return yaw, pitch, roll
	}

	pitch = math.Asin(sinPitch)

	// Roll (x-axis rotation).
	sinRollCosPitch := 2 * (w*x + y*z)
	cosRollCosPitch := 1 - 2*(x*x+y*y)
	roll = math.Atan2(sinRollCosPitch, cosRollCosPitch)

	// Yaw (z-axis rotation).
	sinYawCosPitch := 2 * (w*z + x*y)
	cosYawCosPitch := 1 - 2*(y*y+z*z)
	yaw = math.Atan2(sinYawCosPitch, cosYawCosPitch)

	return yaw, pitch, roll
}
