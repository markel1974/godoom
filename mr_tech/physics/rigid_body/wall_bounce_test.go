package rigid_body

import (
	"math"
	"testing"
)

func TestKeepUprightWallContactNoVelocityRebound(t *testing.T) {
	player := NewEntity(80.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	player.Rebuild(0.0, 0.0, 0.0, 40.0, 40.0, 60.0)
	player.SetKeepUpright(true)
	player.LockUpright()
	player.SetV(300.0, 150.0, 0.0)

	wall := NewEntity(0.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	wall.Rebuild(40.0, -100.0, -100.0, 20.0, 200.0, 200.0)

	var acc Accumulator

	// Off-center impact point in both Y and Z relative to player center (20, 20, 30).
	const nx, ny, nz = -1.0, 0.0, 0.0
	const px, py, pz = 40.0, 32.0, 48.0

	for tick := 0; tick < 8; tick++ {
		if tick > 0 {
			player.WarmStartImpact(wall, nx, ny, nz, px, py, pz, &acc)
		}
		for iter := 0; iter < 10; iter++ {
			player.ResolveImpactAccumulated(wall, nx, ny, nz, px, py, pz, &acc)
		}

		wx, wy, wz := player.GetAngularVelocity()
		if wx != 0.0 || wy != 0.0 || wz != 0.0 {
			t.Fatalf("tick %d: keepUpright entity acquired angular velocity (%v, %v, %v)", tick, wx, wy, wz)
		}
		player.StopAngular()

		vx := player.GetVx()
		if vx < -1e-6 {
			t.Fatalf("tick %d: upright entity rebounded away from zero-restitution wall: vx=%v", tick, vx)
		}
	}

	if vx := player.GetVx(); math.Abs(vx) > 1e-4 {
		t.Fatalf("expected normal velocity to settle at 0 after wall contact, got vx=%v", vx)
	}
	if vy := player.GetVy(); vy <= 0.0 {
		t.Fatalf("expected tangential slide velocity along wall to remain positive, got vy=%v", vy)
	}
}

func TestDynamic6DoFRetainsRotationalImpact(t *testing.T) {
	box := NewEntity(80.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	box.Rebuild(0.0, 0.0, 0.0, 40.0, 40.0, 60.0)
	box.SetV(300.0, 0.0, 0.0)

	wall := NewEntity(0.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	wall.Rebuild(40.0, -100.0, -100.0, 20.0, 200.0, 200.0)

	var acc Accumulator
	box.ResolveImpactAccumulated(wall, -1.0, 0.0, 0.0, 40.0, 32.0, 48.0, &acc)

	_, wy, wz := box.GetAngularVelocity()
	if wy == 0.0 && wz == 0.0 {
		t.Fatalf("expected free 6-DoF rigid body to gain rotational velocity from off-center wall impact")
	}
}

func TestKeepUprightImpactAllocs(t *testing.T) {
	player := NewEntity(80.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	player.Rebuild(0.0, 0.0, 0.0, 40.0, 40.0, 60.0)
	player.SetKeepUpright(true)
	player.LockUpright()

	wall := NewEntity(0.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	wall.Rebuild(40.0, -100.0, -100.0, 20.0, 200.0, 200.0)

	var acc Accumulator

	allocs := testing.AllocsPerRun(100, func() {
		player.SetV(300.0, 150.0, 0.0)
		player.WarmStartImpact(wall, -1.0, 0.0, 0.0, 40.0, 32.0, 48.0, &acc)
		player.ResolveImpactAccumulated(wall, -1.0, 0.0, 0.0, 40.0, 32.0, 48.0, &acc)
	})
	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs per impact solve, got %v", allocs)
	}
}

func TestPerEntityAngularVelocityLimitsAndHighLinearSpeed(t *testing.T) {
	prop := NewEntity(50.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	prop.Rebuild(0.0, 0.0, 0.0, 10.0, 10.0, 10.0)
	prop.SetKeepUpright(false)
	prop.SetDt(1.0 / 120.0)

	defTilt, defYaw := prop.GetAngularVelocityLimits()
	if defTilt != defaultMaxTiltVel || defYaw != defaultMaxYawVel {
		t.Fatalf("expected default angular limits (%v, %v), got (%v, %v)", defaultMaxTiltVel, defaultMaxYawVel, defTilt, defYaw)
	}

	// Verify high linear speed (> 2080 u/s) is never capped by old minThickness/dt calculation.
	prop.SetV(2500.0, 0.0, 0.0)
	prop.Update()
	if vx := prop.GetVx(); vx < 2400.0 {
		t.Fatalf("expected high linear velocity to remain uncapped, got vx=%v", vx)
	}

	// Default entity clamps large off-center torque impulses at defaultMaxTiltVel/defaultMaxYawVel.
	prop.AddImpulseAtOffset(0.0, 0.0, 50000.0, 5.0, 0.0, 0.0)
	prop.AddImpulseAtOffset(0.0, 50000.0, 0.0, 5.0, 0.0, 0.0)
	_, wyProp, wzProp := prop.GetAngularVelocity()
	if math.Abs(wyProp) != defaultMaxTiltVel || math.Abs(wzProp) != defaultMaxYawVel {
		t.Fatalf("expected prop spin clamped to (%v, %v), got (wy=%v, wz=%v)", defaultMaxTiltVel, defaultMaxYawVel, wyProp, wzProp)
	}

	// Entity with raised limits retains higher tilt and yaw speeds cleanly.
	car := NewEntity(50.0, 0.0, 0.2, int(CombineAverage), int(CombineAverage), 0.0)
	car.Rebuild(0.0, 0.0, 0.0, 10.0, 10.0, 10.0)
	car.SetKeepUpright(false)
	car.SetAngularVelocityLimits(8.0, 10.0)
	car.WakeUp()

	car.AddImpulseAtOffset(0.0, 0.0, 50000.0, 5.0, 0.0, 0.0)
	car.AddImpulseAtOffset(0.0, 50000.0, 0.0, 5.0, 0.0, 0.0)
	car.Update()
	_, wyCar, wzCar := car.GetAngularVelocity()
	if math.Abs(wyCar) <= 6.0 || math.Abs(wzCar) <= 8.0 {
		t.Fatalf("expected raised angular limits (8.0, 10.0) to allow high spin, got (wy=%v, wz=%v)", wyCar, wzCar)
	}
}
