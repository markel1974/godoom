package rigid_body

import (
	"testing"
)

func TestWorldScaleAccessors(t *testing.T) {
	// Test GetWorldUnitsPerMeter
	unitsPerMeter := GetWorldUnitsPerMeter()
	if unitsPerMeter != 50.0 {
		t.Errorf("expected 50.0 world units per meter, got %v", unitsPerMeter)
	}

	// Test GetStandardWorldGravity
	gravity := GetStandardWorldGravity()
	expectedGravity := 9.8 * 50.0 // 490.0
	if gravity != expectedGravity {
		t.Errorf("expected standard world gravity %v, got %v", expectedGravity, gravity)
	}

	// Test conversion consistency
	if unitsPerMeter != 50.0 {
		t.Errorf("units per meter should be 50.0")
	}

	t.Logf("World scale: %.1f units/meter", unitsPerMeter)
	t.Logf("Standard gravity: %.1f units/s²", gravity)
}