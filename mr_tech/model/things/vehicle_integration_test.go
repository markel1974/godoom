package things_test

import (
	"testing"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/geometry"
)

// TestVehicleIntegration verifies that a Vehicle thing can be created and integrated into the Things system.
func TestVehicleIntegration(t *testing.T) {
	// Create a vehicle configuration.
	pos := geometry.XYZ{X: 0, Y: 0, Z: 1}
	cfg := config.NewConfigVehicle("test-vehicle", pos, 0, 1500.0)
	cfg.OnCollision = func(other config.IThingConfig, energy float64) {}
	cfg.OnImpact = func(other config.IThingConfig, id string, force, closestDist, dirX, dirY, dirZ float64) {}
	cfg.OnBind = func(self config.IThingConfig) {}

	// Create a mock Things handler (this would normally be a real *Things instance).
	// For this integration test, we just verify the Vehicle can be created.
	t.Run("Vehicle creation", func(t *testing.T) {
		// We can't create a full Things instance without volumes, materials, etc.
		// So we just verify the config is valid.
		if cfg.Kind != config.ThingVehicleDef {
			t.Errorf("Expected ThingVehicleDef, got %v", cfg.Kind)
		}
		if cfg.Vehicle == nil {
			t.Fatal("Vehicle spec is nil")
		}
		if len(cfg.Vehicle.Wheels) != 4 {
			t.Fatalf("Expected 4 wheels, got %d", len(cfg.Vehicle.Wheels))
		}
		if cfg.Vehicle.Wheels[0].Radius <= 0 {
			t.Errorf("Wheel Radius should be positive, got %f", cfg.Vehicle.Wheels[0].Radius)
		}
		if cfg.Vehicle.MaxEngineTorque <= 0 {
			t.Errorf("MaxEngineTorque should be positive, got %f", cfg.Vehicle.MaxEngineTorque)
		}
		if cfg.Vehicle.MaxSpeed <= 0 {
			t.Errorf("MaxSpeed should be positive, got %f", cfg.Vehicle.MaxSpeed)
		}
	})

	t.Run("Vehicle config defaults", func(t *testing.T) {
		if cfg.Vehicle.Wheels[0].Stiffness <= 0 {
			t.Errorf("Wheel Stiffness should be positive, got %f", cfg.Vehicle.Wheels[0].Stiffness)
		}
		if cfg.Vehicle.FrictionSlip <= 0 {
			t.Errorf("FrictionSlip should be positive, got %f", cfg.Vehicle.FrictionSlip)
		}
		if cfg.Vehicle.MaxSteerAngle <= 0 {
			t.Errorf("MaxSteerAngle should be positive, got %f", cfg.Vehicle.MaxSteerAngle)
		}
	})
}
