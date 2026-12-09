package vehicle

import "math"

// Suspension models a vehicle spring-damper assembly with motion ratio, progressive spring rate, and bump stop.
type Suspension struct {
	suspensionRestLength     float64 // Uncompressed spring length
	suspensionMaxTravel      float64 // Maximum spring compression/droop
	suspensionPrevLength     float64 // Internal state tracking
	suspensionLength         float64 // Current spring length
	suspensionForce          float64 // Upward spring force (N)
	springStiffness          float64 // Hooke's spring constant k (N/m)
	springDampingCompression float64 // Damper coefficient in compression (N*s/m)
	springDampingRebound     float64 // Damper coefficient in rebound (N*s/m)

	motionRatio       float64 // Kinematic leverage ratio (wheel_rate = spring_rate * motionRatio^2)
	progressiveCoeff  float64 // Quadratic spring stiffening factor over travel
	bumpStopStart     float64 // Normalized compression fraction [0..1] where bump stop engages
	bumpStopStiffness float64 // Additional bump-stop spring stiffness (N/m)
	antiSquatDive     float64 // Suspension link anti-squat / anti-dive geometry factor [0..1]
	rollCenterRatio   float64 // Geometric roll-center height ratio relative to CoM height [0..1]
	staticCamber      float64 // Static camber angle at ride height (rad)
	camberGain        float64 // Dynamic camber change per unit normalized compression (rad)
	motionRatioSlope  float64 // Motion ratio progression per unit normalized compression
	antiSquatSlope    float64 // Instant-center anti-squat/anti-dive migration over travel
	rollCenterSlope   float64 // Roll-center height ratio migration over travel
}

// NewSuspension creates a Suspension with the given rest length, travel, stiffness, and damping coefficients.
func NewSuspension(restLength, maxTravel, stiffness, dampingComp, dampingReb float64) *Suspension {
	return &Suspension{
		suspensionRestLength:     restLength,
		suspensionMaxTravel:      maxTravel,
		suspensionLength:         restLength,
		suspensionPrevLength:     restLength,
		springStiffness:          stiffness,
		springDampingCompression: dampingComp,
		springDampingRebound:     dampingReb,
		motionRatio:              1.0,
		progressiveCoeff:         0.15,
		bumpStopStart:            0.90,
		bumpStopStiffness:        stiffness * 1.5,
		antiSquatDive:            0.90,
		rollCenterRatio:          0.92,
		staticCamber:             -0.015,
		camberGain:               -0.08,
		motionRatioSlope:         0.10,
		antiSquatSlope:           -0.06,
		rollCenterSlope:          -0.06,
	}
}

// SetKinematics configures travel-dependent suspension arm kinematics (camber curve, motion ratio
// progression, and instant-center migration for anti-geometry and roll center).
func (w *Suspension) SetKinematics(staticCamber, camberGain, motionRatioSlope, antiSquatSlope, rollCenterSlope float64) {
	w.staticCamber = staticCamber
	w.camberGain = camberGain
	w.motionRatioSlope = motionRatioSlope
	w.antiSquatSlope = antiSquatSlope
	w.rollCenterSlope = rollCenterSlope
}

// signedCompression returns normalized compression in [-1..1] (>0 bump, <0 droop).
func (w *Suspension) signedCompression() float64 {
	if w.suspensionMaxTravel <= 1e-4 {
		return 0.0
	}
	s := (w.suspensionRestLength - w.suspensionLength) / w.suspensionMaxTravel
	if s > 1.0 {
		return 1.0
	}
	if s < -1.0 {
		return -1.0
	}
	return s
}

// ComputeCamber returns the kinematic wheel camber angle (rad) for the current suspension travel.
func (w *Suspension) ComputeCamber() float64 {
	return w.staticCamber + w.camberGain*w.signedCompression()
}

// GetEffectiveAntiGeometry returns the travel-dependent anti-squat/anti-dive factor [0..1].
func (w *Suspension) GetEffectiveAntiGeometry() float64 {
	return clamp01(w.antiSquatDive + w.antiSquatSlope*w.signedCompression())
}

// GetEffectiveRollCenterRatio returns the travel-dependent roll-center height ratio [0..1].
func (w *Suspension) GetEffectiveRollCenterRatio() float64 {
	return clamp01(w.rollCenterRatio + w.rollCenterSlope*w.signedCompression())
}

// SetAntiGeometry configures the suspension link anti-squat / anti-dive geometry factor [0..1].
func (w *Suspension) SetAntiGeometry(factor float64) {
	w.antiSquatDive = clamp01(factor)
}

// GetAntiGeometry returns the suspension link anti-squat / anti-dive geometry factor.
func (w *Suspension) GetAntiGeometry() float64 {
	return w.antiSquatDive
}

// SetRollCenterRatio configures the suspension geometric roll-center height ratio [0..1].
func (w *Suspension) SetRollCenterRatio(ratio float64) {
	w.rollCenterRatio = clamp01(ratio)
}

// GetRollCenterRatio returns the suspension geometric roll-center height ratio.
func (w *Suspension) GetRollCenterRatio() float64 {
	return w.rollCenterRatio
}

// SetGeometry configures the suspension kinematic motion ratio, progressive spring rate, and bump stop.
func (w *Suspension) SetGeometry(motionRatio, progressiveCoeff, bumpStopStart, bumpStopStiffness float64) {
	if motionRatio > 0.0 {
		w.motionRatio = motionRatio
	}
	if progressiveCoeff >= 0.0 {
		w.progressiveCoeff = progressiveCoeff
	}
	w.bumpStopStart = clamp01(bumpStopStart)
	if bumpStopStiffness >= 0.0 {
		w.bumpStopStiffness = bumpStopStiffness
	}
}

// Reset restores the suspension length state to rest length and clears the accumulated force.
func (w *Suspension) Reset() {
	w.suspensionLength = w.suspensionRestLength
	w.suspensionPrevLength = w.suspensionRestLength
	w.suspensionForce = 0.0
}

// Compute clamps the suspension length, updates spring-damper state and force, and returns the clamped length.
func (w *Suspension) Compute(dt float64, suspLen float64) float64 {
	if suspLen < w.suspensionRestLength-w.suspensionMaxTravel {
		suspLen = w.suspensionRestLength - w.suspensionMaxTravel
	}
	if suspLen > w.suspensionRestLength+w.suspensionMaxTravel {
		suspLen = w.suspensionRestLength + w.suspensionMaxTravel
	}
	w.suspensionLength = suspLen

	// Spring compression distance x > 0 when compressed
	compression := w.suspensionRestLength - w.suspensionLength

	// Spring velocity (positive = compressing, negative = extending)
	suspVel := (w.suspensionPrevLength - w.suspensionLength) / dt
	w.suspensionPrevLength = w.suspensionLength

	damping := w.springDampingCompression
	if suspVel < 0.0 {
		damping = w.springDampingRebound
	}

	// Effective wheel rate scales with travel-dependent motionRatio^2 and progressive compression
	effMR := w.motionRatio + w.motionRatioSlope*w.signedCompression()
	if effMR < 0.2 {
		effMR = 0.2
	}
	mrSq := effMR * effMR
	compRatio := 0.0
	if w.suspensionMaxTravel > 1e-4 && compression > 0.0 {
		compRatio = compression / w.suspensionMaxTravel
	}
	effStiffness := w.springStiffness * mrSq * (1.0 + w.progressiveCoeff*compRatio*compRatio)
	effDamping := damping * mrSq

	force := effStiffness*compression + effDamping*suspVel

	// Progressive bump-stop cushion near full compression
	if compRatio > w.bumpStopStart {
		bumpPen := compression - w.bumpStopStart*w.suspensionMaxTravel
		force += w.bumpStopStiffness * mrSq * bumpPen
		if suspVel > 0.0 {
			force += effDamping * 0.5 * suspVel
		}
	}

	if force < 0.0 {
		force = 0.0
	}
	w.suspensionForce = force

	return suspLen
}

// GetForce returns the current upward suspension force in newtons.
func (w *Suspension) GetForce() float64 {
	return w.suspensionForce
}

// GetRestLength returns the suspension's uncompressed spring length.
func (w *Suspension) GetRestLength() float64 {
	return w.suspensionRestLength
}

// GetMaxTravel returns the maximum suspension compression or droop distance.
func (w *Suspension) GetMaxTravel() float64 {
	return w.suspensionMaxTravel
}

// GetLength returns the current suspension spring length.
func (w *Suspension) GetLength() float64 {
	return w.suspensionLength
}

// GetTravelRatio returns the normalized suspension extension in [0..1] across full travel.
func (w *Suspension) GetTravelRatio() float64 {
	return (w.suspensionLength - (w.suspensionRestLength - w.suspensionMaxTravel)) / (2.0 * w.suspensionMaxTravel)
}

// AddForce adjusts the upward suspension force by delta and clamps it to >= 0.
func (w *Suspension) AddForce(delta float64) {
	w.suspensionForce += delta
	if w.suspensionForce < 0.0 {
		w.suspensionForce = 0.0
	}
}

// EnsureSupportForWeight scales spring stiffness and damping (preserving damping ratio) if the
// configured spring cannot support staticWheelLoad within 15% of max travel (e.g., high GForce worlds).
func (w *Suspension) EnsureSupportForWeight(staticWheelLoad float64) {
	if staticWheelLoad <= 0.0 || w.suspensionMaxTravel <= 1e-4 || w.springStiffness <= 0.0 {
		return
	}
	mrSq := w.motionRatio * w.motionRatio
	minStiffness := staticWheelLoad / (0.15 * w.suspensionMaxTravel * mrSq)
	if w.springStiffness < minStiffness {
		scale := minStiffness / w.springStiffness
		dampScale := math.Sqrt(scale)
		w.springStiffness = minStiffness
		w.bumpStopStiffness *= scale
		w.springDampingCompression *= dampScale
		w.springDampingRebound *= dampScale
	}
}
