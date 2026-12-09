package vehicle

// Suspension models a vehicle spring-damper assembly that tracks travel and computes upward force.
type Suspension struct {
	suspensionRestLength     float64 // Uncompressed spring length
	suspensionMaxTravel      float64 // Maximum spring compression/droop
	suspensionPrevLength     float64 // Internal state tracking
	suspensionLength         float64 // Current spring length
	suspensionForce          float64 // Upward spring force (N)
	springStiffness          float64 // Hooke's spring constant k (N/m)
	springDampingCompression float64 // Damper coefficient in compression (N*s/m)
	springDampingRebound     float64 // Damper coefficient in rebound (N*s/m)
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

	// Hooke's spring force with viscous damping: F = k*x + c*v
	force := w.springStiffness*compression + damping*suspVel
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
