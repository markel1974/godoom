package vehicle

import (
	"math"
	"testing"

	"github.com/markel1974/godoom/mr_tech/config"
	"github.com/markel1974/godoom/mr_tech/physics/rigid_body"
)

// flatFloorRaycast simulates an infinite flat ground plane at Z = 0.
func flatFloorRaycast(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (float64, float64, float64, float64, bool) {
	if dirZ >= -1e-6 {
		return 0, 0, 0, 1, false
	}
	t := fromZ / (-dirZ)
	if t >= 0.0 && t <= maxDist {
		return t, 0, 0, 1, true
	}
	return 0, 0, 0, 1, false
}

func newTestVehicleChassis(mass, cx, cy, cz, w, h, d float64) *rigid_body.Entity {
	ent := rigid_body.NewEntity(mass, 0.0, 0.5, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 9.81)
	ent.Rebuild(cx-w*0.5, cy-h*0.5, cz-d*0.5, w, h, d)
	ent.SetKeepUpright(false)
	ent.SetOnGround(false)
	ent.WakeUp()
	return ent
}

func newTestVehicle(chassis *rigid_body.Entity) *RaycastVehicle {
	spec := config.NewVehicleDefault()
	spec.MaxEngineTorque = 4000.0
	spec.MaxBrakeTorque = 6000.0
	spec.MaxSpeed = 40.0
	spec.AntiRollBarStiffness = 2000.0
	veh := NewRaycastVehicle(chassis, flatFloorRaycast, spec.MaxEngineTorque, spec.MaxBrakeTorque, spec.MaxSteerAngle, spec.AntiRollBarStiffness, spec.DownforceCoeff)
	veh.SetMaxSpeed(spec.MaxSpeed)
	veh.Setup(0.4, 0.35, 0.35, 0.2)
	for _, w := range spec.Wheels {
		veh.AddWheel(0.4, 0.6, 1.0, 28000.0, 2200.0, 3200.0, 2.0, 15.0, w.IsFront, w.IsLeft, w.IsSteerable, w.IsDrive)
	}
	veh.Finalize()
	return veh
}

func stepTestChassis(ent *rigid_body.Entity) {
	ent.Update()
	dx, dy, dz := ent.GetFrameDisplacement()
	ent.AddTo(dx, dy, dz)
}

func TestVehicleSuspensionSettling(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	// Sedan chassis with COM at Z = 0.8m above ground (X=length, Y=width, Z=height)
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	chassis.SetDt(dt)

	// Simulate 120 frames (2 seconds) of resting on suspension
	for range 120 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// All 4 wheels must be contacting ground with positive suspension support force
	for i := 0; i < veh.WheelsLen(); i++ {
		w := veh.wheels[i]
		if !w.inContact {
			t.Fatalf("expected wheel %d to contact ground", i)
		}
		if w.suspensionForce < 1000.0 {
			t.Fatalf("wheel %d suspension force too low: %.1f N", i, w.suspensionForce)
		}
	}

	// Vertical velocity must be calm and close to rest
	_, _, vz := chassis.GetVelocity()
	if math.Abs(vz) > 0.5 {
		t.Fatalf("chassis vertical velocity not settled: vz = %.4f", vz)
	}
}

func TestVehicleDriveBrakingAndReverse(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	chassis.SetDt(dt)

	// 1. Settle on ground for 30 ticks
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// 2. Full throttle forward along +X axis for 60 ticks (1 second)
	veh.SetThrottle(1.0)
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vxAccel, _, _ := chassis.GetVelocity()
	if vxAccel < 5.0 {
		t.Fatalf("vehicle failed to accelerate forward: vx = %.2f m/s", vxAccel)
	}

	// 3. Brake with S (SetBrake) until stopped/slowed
	veh.SetThrottle(0.0)
	veh.SetBrake(1.0)
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vxBrake, _, _ := chassis.GetVelocity()
	if vxBrake >= vxAccel*0.4 {
		t.Fatalf("vehicle failed to brake effectively: vx before=%.2f, after=%.2f", vxAccel, vxBrake)
	}

	// 4. Continue holding S -> transitions into reverse gear
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vxRev, _, _ := chassis.GetVelocity()
	if vxRev >= -2.0 {
		t.Fatalf("vehicle failed to engage reverse gear: vx = %.2f", vxRev)
	}

	// 5. Press W while reversing -> brakes reverse then accelerates forward again
	veh.SetBrake(0.0)
	veh.SetThrottle(1.0)
	for range 90 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vxBackFwd, _, _ := chassis.GetVelocity()
	if vxBackFwd <= 2.0 {
		t.Fatalf("vehicle failed to recover from reverse to forward: vx = %.2f", vxBackFwd)
	}
}

func TestVehicleMaxSpeedCap(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)
	veh.SetMaxEngineTorque(50000.0)
	veh.SetMaxSpeed(15.0)

	dt := 1.0 / 60.0
	chassis.SetDt(dt)

	veh.SetThrottle(1.0)
	for range 120 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vx, _, _ := chassis.GetVelocity()
	if vx > 15.5 {
		t.Fatalf("expected forward speed capped near MaxSpeed=15.0, got vx=%.2f", vx)
	}
}

func TestVehicleSteeringAndCornering(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	chassis.SetDt(dt)

	// Settle and accelerate forward
	veh.SetThrottle(1.0)
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Apply left steer while driving
	veh.SetSteer(1.0)
	for range 40 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Vehicle must develop positive yaw rate (turning left around +Z axis)
	_, _, wz := chassis.GetAngularVelocity()
	if wz < 0.15 {
		t.Fatalf("vehicle failed to generate left cornering yaw response: wz = %.4f", wz)
	}
}

func TestVehicleHandbrakeDrift(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	chassis.SetDt(dt)

	// Accelerate to high speed
	veh.SetThrottle(1.0)
	for range 80 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Turn and rip handbrake!
	veh.SetSteer(1.0)
	veh.SetHandbrake(true)
	for range 20 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Rear wheels must have high skid factor indicating drift
	rearLeft := veh.wheels[2]
	rearRight := veh.wheels[3]
	if rearLeft.skidFactor < 0.5 && rearRight.skidFactor < 0.5 {
		t.Fatalf("expected rear wheels to break traction during handbrake drift: left=%.2f, right=%.2f",
			rearLeft.skidFactor, rearRight.skidFactor)
	}
}

func TestVehicleZeroHeapAllocations(t *testing.T) {
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	veh.SetThrottle(0.8)
	veh.SetSteer(0.5)

	allocs := testing.AllocsPerRun(100, func() {
		veh.Update(dt)
	})
	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs in vehicle Update, got %v", allocs)
	}
}

func TestVehicleChassisAngularVelocityLimits(t *testing.T) {
	chassis := newTestVehicleChassis(1500.0, 0, 0, 2.0, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	maxTilt, maxYaw := chassis.GetAngularVelocityLimits()
	if maxTilt != vehicleMaxTiltVel || maxYaw != vehicleMaxYawVel {
		t.Fatalf("expected vehicle limits (%v, %v), got (%v, %v)", vehicleMaxTiltVel, vehicleMaxYawVel, maxTilt, maxYaw)
	}

	// Apply strong off-center side impact producing > 2.5 rad/s roll and > 4.5 rad/s yaw without exceeding vehicle caps.
	veh.applyWorldForceAtPoint(0.0, 500000.0, 0.0, 2.0, 0.9, 1.2, 0.0, 0.0, 2.0)
	dt := 1.0 / 60.0
	chassis.SetDt(dt)
	stepTestChassis(chassis)

	wx, _, wz := chassis.GetAngularVelocity()
	if math.Abs(wx) <= 2.5 || math.Abs(wx) > vehicleMaxTiltVel {
		t.Fatalf("expected vehicle roll beyond prop cap 2.5 and <= %v, got wx=%v", vehicleMaxTiltVel, wx)
	}
	if math.Abs(wz) <= 4.5 || math.Abs(wz) > vehicleMaxYawVel {
		t.Fatalf("expected vehicle yaw beyond prop cap 4.5 and <= %v, got wz=%v", vehicleMaxYawVel, wz)
	}
}
