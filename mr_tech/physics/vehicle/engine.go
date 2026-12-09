package vehicle

// Engine represents a vehicle engine with normalized rotational speed telemetry.
type Engine struct {
	rpm float64 // normalized [0.2..1.0]
}

// NewEngine creates a new Engine with default settings.
func NewEngine() *Engine {
	return &Engine{}
}

// GetRPM returns the normalized engine RPM in the range [0.2..1.0].
func (e *Engine) GetRPM() float64 {
	return e.rpm
}

// SetRPM sets the engine's normalized RPM value.
func (e *Engine) SetRPM(rpm float64) {
	e.rpm = rpm
}
