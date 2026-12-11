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

func newTestVehicleFromSpec(chassis *rigid_body.Entity, raycastFn RaycastFn, sc *config.VehicleSpec) *Vehicle {
	eSpec := sc.Engine
	tSpec := sc.Transmission
	dSpec := sc.Differential
	wheels := NewWheelsStore()
	engine := NewEngine(eSpec.IdleRPM, eSpec.RedlineRPM, eSpec.RevLimitRPM, eSpec.BrakeCoeff, eSpec.Inertia, eSpec.MaxTorque)
	transmission := NewTransmission(engine, tSpec.GearTopFractions, tSpec.GearTorqueMults, tSpec.GearRatios, tSpec.ReverseRatio, tSpec.FinalDrive, sc.ReverseEngageSpeed, sc.ReverseTorqueRatio, sc.MaxSpeed)
	differentials := NewDifferentials(sc.AxleCount, dSpec.FrontBias, dSpec.FrontLock, dSpec.RearLock, sc.AntiRollBarStiffness)
	steer := NewSteer(sc.MaxSteerAngle, sc.SteerSlewRate)
	veh := NewVehicle(chassis, raycastFn, wheels, engine, transmission, differentials, steer, sc.DownforceCoeff, sc.DriveSlewRate)
	veh.Setup(sc.WheelHalfWidthScale, sc.WheelFrontDistScale, sc.WheelRearDistScale, sc.WheelDownDist)
	for _, ws := range sc.Wheels {
		suspension := NewSuspension(ws.RestLen, ws.MaxTravel, ws.Stiffness, ws.DampComp, ws.DampReb)
		brake := NewBrake(ws.HasHandbrake, ws.BrakeBias, ws.MaxBrakeTorque)
		wheel := NewWheel(raycastFn, suspension, brake, ws.Radius, ws.Grip, ws.CornerStiff, ws.Axle, ws.IsFront, ws.IsSteerable, ws.IsDrive)
		veh.AddWheel(wheel, ws.IsFront, ws.IsLeft)
	}
	veh.Finalize()
	return veh
}

func newTestVehicle(chassis *rigid_body.Entity) *Vehicle {
	spec := config.NewVehicleDefault()
	spec.Engine.MaxTorque = 350.0
	spec.MaxSpeed = 40.0
	spec.AntiRollBarStiffness = 2000.0
	spec.WheelHalfWidthScale = 0.4
	spec.WheelFrontDistScale = 0.35
	spec.WheelRearDistScale = 0.35
	spec.WheelDownDist = 0.2
	for _, w := range spec.Wheels {
		w.Radius = 0.4
		w.RestLen = 0.6
		w.MaxTravel = 1.0
		w.Stiffness = 28000.0
		w.DampComp = 2200.0
		w.DampReb = 3200.0
		w.Grip = 2.0
		w.CornerStiff = 15.0
		w.MaxBrakeTorque = 6000.0
	}
	return newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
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
		w := veh.GetWheelAt(i)
		if !w.inContact {
			t.Fatalf("expected wheel %d to contact ground", i)
		}
		if w.suspension.GetForce() < 1000.0 {
			t.Fatalf("wheel %d suspension force too low: %.1f N", i, w.suspension.GetForce())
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

	// 2. Full throttle forward along +X axis for 70 ticks (~1.17 seconds)
	veh.SetThrottle(1.0)
	for range 70 {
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
	rearLeft := veh.GetWheelAt(2)
	rearRight := veh.GetWheelAt(3)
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
	veh.GetEntity().AddForceAtPoint(0.0, 500000.0, 0.0, 2.0, 0.9, 1.2)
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

func TestVehicleDifferentialDistribution(t *testing.T) {
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	// Make all 4 wheels driven to test AWD bias + per-axle diff
	for i := 0; i < veh.WheelsLen(); i++ {
		w := veh.GetWheelAt(i)
		w.isDrive = true
		w.inContact = true
		w.suspension.suspensionForce = 4000.0
	}

	wheels := veh.GetWheels()
	wheels.Finalize()
	veh.SetDifferential(0.30, 0.0, 1.0)
	veh.SetCenterLock(0.0)
	veh.differentials.Compute(1000.0)

	// AWD 30/70 split on level ground: front 150+150, rear 350+350
	if math.Abs(veh.GetWheelAt(0).driveTorque-150.0) > 1e-6 || math.Abs(veh.GetWheelAt(1).driveTorque-150.0) > 1e-6 {
		t.Fatalf("expected equal front torque 150/150, got %.2f / %.2f", veh.GetWheelAt(0).driveTorque, veh.GetWheelAt(1).driveTorque)
	}
	if math.Abs(veh.GetWheelAt(2).driveTorque-350.0) > 1e-6 || math.Abs(veh.GetWheelAt(3).driveTorque-350.0) > 1e-6 {
		t.Fatalf("expected equal rear torque 350/350, got %.2f / %.2f", veh.GetWheelAt(2).driveTorque, veh.GetWheelAt(3).driveTorque)
	}

	// Unload left wheels (front-left & rear-left off the ground)
	veh.GetWheelAt(0).inContact = false
	veh.GetWheelAt(2).inContact = false
	veh.differentials.Compute(1000.0)

	// Open front diff loses torque to the grounded wheel; locked rear diff transfers 100% of rear torque to rear-right
	if math.Abs(veh.GetWheelAt(1).driveTorque) > 1e-6 {
		t.Fatalf("expected open front diff to deliver ~0 torque when opposite wheel is airborne, got %.2f", veh.GetWheelAt(1).driveTorque)
	}
	if math.Abs(veh.GetWheelAt(3).driveTorque-700.0) > 1e-6 {
		t.Fatalf("expected locked rear diff to transfer 700 torque to grounded wheel, got %.2f", veh.GetWheelAt(3).driveTorque)
	}

	// Center diff lock shifts torque from an unloaded front axle to a loaded rear axle
	veh.GetWheelAt(1).inContact = false
	veh.SetCenterLock(1.0)
	veh.differentials.Compute(1000.0)
	if math.Abs(veh.GetWheelAt(3).driveTorque-1000.0) > 1e-6 {
		t.Fatalf("expected center diff lock to transfer 1000 torque to loaded rear axle, got %.2f", veh.GetWheelAt(3).driveTorque)
	}

	// Verify FWD (100% front, 0% rear) and RWD (0% front, 100% rear) regardless of frontBias
	for i := 0; i < veh.WheelsLen(); i++ {
		w := veh.GetWheelAt(i)
		w.inContact = true
		w.suspension.suspensionForce = 4000.0
	}
	veh.SetDifferential(0.35, 0.0, 1.0)
	veh.SetCenterLock(0.0)

	// FWD: front wheels driven, rear wheels undriven
	veh.GetWheelAt(0).isDrive = true
	veh.GetWheelAt(1).isDrive = true
	veh.GetWheelAt(2).isDrive = false
	veh.GetWheelAt(3).isDrive = false
	wheels.Finalize()
	veh.differentials.Compute(1000.0)
	if math.Abs(veh.GetWheelAt(0).driveTorque-500.0) > 1e-6 || math.Abs(veh.GetWheelAt(1).driveTorque-500.0) > 1e-6 ||
		veh.GetWheelAt(2).driveTorque != 0.0 || veh.GetWheelAt(3).driveTorque != 0.0 {
		t.Fatalf("expected FWD 500/500/0/0, got %.1f/%.1f/%.1f/%.1f",
			veh.GetWheelAt(0).driveTorque, veh.GetWheelAt(1).driveTorque, veh.GetWheelAt(2).driveTorque, veh.GetWheelAt(3).driveTorque)
	}

	// RWD: rear wheels driven, front wheels undriven
	veh.GetWheelAt(0).isDrive = false
	veh.GetWheelAt(1).isDrive = false
	veh.GetWheelAt(2).isDrive = true
	veh.GetWheelAt(3).isDrive = true
	wheels.Finalize()
	veh.differentials.Compute(1000.0)
	if veh.GetWheelAt(0).driveTorque != 0.0 || veh.GetWheelAt(1).driveTorque != 0.0 ||
		math.Abs(veh.GetWheelAt(2).driveTorque-500.0) > 1e-6 || math.Abs(veh.GetWheelAt(3).driveTorque-500.0) > 1e-6 {
		t.Fatalf("expected RWD 0/0/500/500, got %.1f/%.1f/%.1f/%.1f",
			veh.GetWheelAt(0).driveTorque, veh.GetWheelAt(1).driveTorque, veh.GetWheelAt(2).driveTorque, veh.GetWheelAt(3).driveTorque)
	}
}

func TestVehicleAckermannAndSlopeNormals(t *testing.T) {
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	// Left turn: inner front-left wheel (hardpointY > 0) must steer more sharply than outer front-right wheel.
	veh.SetSteer(1.0)
	veh.Update(1.0 / 60.0)
	flAngle := veh.GetWheelAt(0).GetSteeringAngle()
	frAngle := veh.GetWheelAt(1).GetSteeringAngle()
	if !(flAngle > frAngle && frAngle > 0.0) {
		t.Fatalf("expected Ackermann left turn flAngle > frAngle > 0, got fl=%.4f fr=%.4f", flAngle, frAngle)
	}

	// Contact normal on a ramp tilts suspension force along the ground normal.
	w := veh.GetWheelAt(0)
	w.inContact = true
	w.suspension.suspensionForce = 1000.0
	invSqrt2 := 1.0 / math.Sqrt(2.0)
	w.hitNormal = [3]float64{invSqrt2, 0.0, invSqrt2}
	w.ctx.Compute(1.0 / 60.0)
	fx, fy, fz, _, _, _, ok := w.ComputeSuspensionForce()
	if !ok || math.Abs(fx-500.0) > 1e-3 || math.Abs(fy) > 1e-3 || math.Abs(fz-500.0) > 1e-3 {
		t.Fatalf("expected slope suspension force (500, 0, 500), got (%.2f, %.2f, %.2f) ok=%v", fx, fy, fz, ok)
	}
}

func TestVehicleWheelInertiaAndSlipRatio(t *testing.T) {
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)

	dt := 1.0 / 60.0
	veh.SetThrottle(1.0)
	for range 10 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	rearRight := veh.GetWheelAt(3)
	if rearRight.angularVelocity <= 0.0 {
		t.Fatalf("expected positive angular velocity under throttle, got %.4f", rearRight.angularVelocity)
	}
	if rearRight.GetLongSlip() <= 0.0 {
		t.Fatalf("expected positive longitudinal slip ratio under acceleration, got %.4f", rearRight.GetLongSlip())
	}
}

func TestVehicleQuantitativeHandlingScenarios(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	// 1. Braking in a turn: reduces speed while turning stably
	t.Run("BrakingInTurn", func(t *testing.T) {
		chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
		veh := newTestVehicle(chassis)
		chassis.SetDt(dt)
		for range 25 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		veh.SetThrottle(1.0)
		for range 80 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		vBefore, _, _ := chassis.GetVelocity()
		veh.SetThrottle(0.0)
		veh.SetBrake(0.35)
		veh.SetSteer(0.7)
		for range 12 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		vAfter, _, _ := chassis.GetVelocity()
		_, _, wz := chassis.GetAngularVelocity()
		if vAfter >= vBefore || wz <= 0.05 {
			t.Fatalf("expected trail-braking in left turn to slow vehicle and yaw left: vBefore=%.2f vAfter=%.2f wz=%.3f", vBefore, vAfter, wz)
		}
	})

	// 2. Corner exit acceleration & longitudinal load transfer (measure before vs after delta)
	t.Run("CornerExitAndLoadTransfer", func(t *testing.T) {
		chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
		veh := newTestVehicle(chassis)
		chassis.SetDt(dt)
		for range 90 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		frontBefore := veh.GetWheelAt(0).suspension.GetForce() + veh.GetWheelAt(1).suspension.GetForce()
		rearBefore := veh.GetWheelAt(2).suspension.GetForce() + veh.GetWheelAt(3).suspension.GetForce()

		veh.SetSteer(0.5)
		veh.SetThrottle(1.0)
		for range 30 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		frontAfter := veh.GetWheelAt(0).suspension.GetForce() + veh.GetWheelAt(1).suspension.GetForce()
		rearAfter := veh.GetWheelAt(2).suspension.GetForce() + veh.GetWheelAt(3).suspension.GetForce()
		deltaFront := frontAfter - frontBefore
		deltaRear := rearAfter - rearBefore
		shift := deltaRear - deltaFront
		if deltaFront >= 0.0 || shift <= 50.0 {
			t.Fatalf("expected measurable squat load transfer (deltaFront < 0, shift > 50): deltaFront=%.1f deltaRear=%.1f shift=%.1f",
				deltaFront, deltaRear, shift)
		}
	})

	// 3. Understeer vs Oversteer (handbrake): rear slip & skid increase sharply during oversteer
	t.Run("UndersteerVsOversteer", func(t *testing.T) {
		makeCorneringCar := func(handbrake bool) (float64, float64) {
			chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
			veh := newTestVehicle(chassis)
			chassis.SetDt(dt)
			for range 25 {
				veh.Update(dt)
				stepTestChassis(chassis)
			}
			veh.SetThrottle(1.0)
			for range 80 {
				veh.Update(dt)
				stepTestChassis(chassis)
			}
			veh.SetThrottle(0.0)
			veh.SetSteer(1.0)
			veh.SetHandbrake(handbrake)
			for range 15 {
				veh.Update(dt)
				stepTestChassis(chassis)
			}
			return math.Abs(veh.GetWheelAt(2).latForce), veh.GetWheelAt(2).skidFactor
		}
		normalLat, normalSkid := makeCorneringCar(false)
		driftLat, driftSkid := makeCorneringCar(true)
		if driftSkid <= normalSkid || driftLat >= normalLat {
			t.Fatalf("expected oversteer (handbrake) rear skid > normal and lateral grip < normal: normal=(%.1f,%.3f) drift=(%.1f,%.3f)",
				normalLat, normalSkid, driftLat, driftSkid)
		}
	})

	// 4. AWD center differential lock under single-axle traction loss
	t.Run("AWDCenterLockSingleAxleLoss", func(t *testing.T) {
		chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
		veh := newTestVehicle(chassis)
		for i := 0; i < veh.WheelsLen(); i++ {
			w := veh.GetWheelAt(i)
			w.isDrive = true
			w.inContact = true
			w.suspension.suspensionForce = 4000.0
		}
		// Front axle completely loses contact
		veh.GetWheelAt(0).inContact = false
		veh.GetWheelAt(1).inContact = false

		veh.GetWheels().Finalize()
		veh.SetDifferential(0.40, 0.0, 0.0)
		veh.SetCenterLock(0.0)
		veh.differentials.Compute(1000.0)
		rearOpen := veh.GetWheelAt(2).driveTorque + veh.GetWheelAt(3).driveTorque

		veh.SetCenterLock(1.0)
		veh.differentials.Compute(1000.0)
		rearLocked := veh.GetWheelAt(2).driveTorque + veh.GetWheelAt(3).driveTorque

		if rearLocked <= rearOpen || math.Abs(rearLocked-1000.0) > 1e-6 {
			t.Fatalf("expected centerLock=1.0 to send 1000 Nm to grounded rear axle (open=%.1f, locked=%.1f)", rearOpen, rearLocked)
		}
	})

	// 5. Manual transmission neutral -> reverse clutch engagement
	t.Run("ManualNeutralToReverseClutch", func(t *testing.T) {
		chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
		veh := newTestVehicle(chassis)
		chassis.SetDt(dt)
		for range 30 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		tr := veh.transmission
		tr.SetAuto(false)
		tr.SetGear(0) // Neutral: clutch drops to 0.0
		veh.SetThrottle(0.5)
		veh.Update(dt)
		stepTestChassis(chassis)
		if veh.engine.GetClutch() != 0.0 {
			t.Fatalf("expected clutch=0.0 in manual neutral, got %.2f", veh.engine.GetClutch())
		}

		// Shift from neutral into reverse (-1) and accelerate backward
		tr.SetGear(-1)
		veh.SetThrottle(1.0)
		for range 45 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		vx, _, _ := chassis.GetVelocity()
		if veh.engine.GetClutch() <= 0.0 || vx >= -1.0 {
			t.Fatalf("expected manual reverse after neutral to engage clutch and accelerate backward: clutch=%.2f vx=%.2f",
				veh.engine.GetClutch(), vx)
		}
	})

	// 6. Real game config.NewVehicleDefault() standstill stability (no earthquake)
	t.Run("DefaultConfigStandstillStability", func(t *testing.T) {
		spec := config.NewVehicleDefault()
		chassis := newTestVehicleChassis(1500.0, 0, 0, 12.0, 40.0, 18.0, 14.0)
		veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
		chassis.SetDt(dt)

		for range 120 {
			veh.Update(dt)
			stepTestChassis(chassis)
		}
		wx, wy, wz := chassis.GetAngularVelocity()
		vx, vy, vz := chassis.GetVelocity()
		if math.Abs(wx) > 0.2 || math.Abs(wy) > 0.2 || math.Abs(wz) > 0.2 || math.Abs(vx) > 0.5 || math.Abs(vy) > 0.5 || math.Abs(vz) > 0.5 {
			t.Fatalf("expected calm standstill with NewVehicleDefault, got v=(%.3f,%.3f,%.3f) w=(%.3f,%.3f,%.3f)",
				vx, vy, vz, wx, wy, wz)
		}
	})
}

func TestVehicleOscillations(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
	chassis.SetDt(dt)

	// 1. Settle on ground, then monitor 120 ticks at standstill for high-frequency vibration.
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	var prevVx, prevVy, prevWx, prevWy float64
	var vxFlips, vyFlips, wxFlips, wyFlips int
	var maxAbsVx, maxAbsVy, maxAbsWx, maxAbsWy float64
	for range 120 {
		veh.Update(dt)
		stepTestChassis(chassis)
		vx, vy, _ := chassis.GetVelocity()
		wx, wy, _ := chassis.GetAngularVelocity()
		if prevVx*vx < 0 && math.Abs(vx) > 0.01 {
			vxFlips++
		}
		if prevVy*vy < 0 && math.Abs(vy) > 0.01 {
			vyFlips++
		}
		if prevWx*wx < 0 && math.Abs(wx) > 0.01 {
			wxFlips++
		}
		if prevWy*wy < 0 && math.Abs(wy) > 0.01 {
			wyFlips++
		}
		prevVx, prevVy, prevWx, prevWy = vx, vy, wx, wy
		maxAbsVx = math.Max(maxAbsVx, math.Abs(vx))
		maxAbsVy = math.Max(maxAbsVy, math.Abs(vy))
		maxAbsWx = math.Max(maxAbsWx, math.Abs(wx))
		maxAbsWy = math.Max(maxAbsWy, math.Abs(wy))
	}
	if maxAbsVx > 0.1 || maxAbsVy > 0.1 || maxAbsWx > 0.05 || maxAbsWy > 0.05 || vxFlips > 4 || vyFlips > 4 || wxFlips > 4 || wyFlips > 4 {
		t.Fatalf("standstill oscillation detected: max=(vx=%.4f, vy=%.4f, wx=%.4f, wy=%.4f) flips=(vx=%d, vy=%d, wx=%d, wy=%d)",
			maxAbsVx, maxAbsVy, maxAbsWx, maxAbsWy, vxFlips, vyFlips, wxFlips, wyFlips)
	}

	// 2. Accelerate, steer, brake to a stop (matched torque/mass), then verify post-stop damping without ringing.
	chassis2 := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh2 := newTestVehicle(chassis2)
	chassis2.SetDt(dt)
	for range 30 {
		veh2.Update(dt)
		stepTestChassis(chassis2)
	}
	veh2.SetThrottle(1.0)
	veh2.SetSteer(0.4)
	for range 45 {
		veh2.Update(dt)
		stepTestChassis(chassis2)
	}
	veh2.SetThrottle(0.0)
	veh2.SetSteer(0.0)
	veh2.SetBrake(1.0)
	for range 90 {
		veh2.Update(dt)
		stepTestChassis(chassis2)
	}
	veh2.SetBrake(0.0)

	maxAbsVy, maxAbsWx, maxAbsWy = 0, 0, 0
	vyFlips, wxFlips, wyFlips = 0, 0, 0
	prevVy, prevWx, prevWy = 0, 0, 0
	for range 60 {
		veh2.Update(dt)
		stepTestChassis(chassis2)
		_, vy, _ := chassis2.GetVelocity()
		wx, wy, _ := chassis2.GetAngularVelocity()
		if prevVy*vy < 0 && math.Abs(vy) > 0.01 {
			vyFlips++
		}
		if prevWx*wx < 0 && math.Abs(wx) > 0.01 {
			wxFlips++
		}
		if prevWy*wy < 0 && math.Abs(wy) > 0.01 {
			wyFlips++
		}
		prevVy, prevWx, prevWy = vy, wx, wy
		maxAbsVy = math.Max(maxAbsVy, math.Abs(vy))
		maxAbsWx = math.Max(maxAbsWx, math.Abs(wx))
		maxAbsWy = math.Max(maxAbsWy, math.Abs(wy))
	}
	if maxAbsVy > 0.75 || maxAbsWx > 0.05 || maxAbsWy > 0.05 || vyFlips > 4 || wxFlips > 4 || wyFlips > 4 {
		t.Fatalf("post-braking oscillation detected: max=(vy=%.4f, wx=%.4f, wy=%.4f) flips=(vy=%d, wx=%d, wy=%d)",
			maxAbsVy, maxAbsWx, maxAbsWy, vyFlips, wxFlips, wyFlips)
	}

	// 3. Standstill on uneven/sloped ground with real surface normals (no micro-vibration)
	slopedBumpyRaycast := func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (float64, float64, float64, float64, bool) {
		if dirZ >= -1e-6 {
			return 0, 0, 0, 1, false
		}
		floorZ := 0.05*math.Sin(fromX*0.1+fromY*0.15) + 0.02*fromX
		dist := (fromZ - floorZ) / (-dirZ)
		if dist >= 0.0 && dist <= maxDist {
			hx := fromX + dirX*dist
			hy := fromY + dirY*dist
			dzdx := 0.005*math.Cos(hx*0.1+hy*0.15) + 0.02
			dzdy := 0.0075 * math.Cos(hx*0.1+hy*0.15)
			nx, ny, nz := -dzdx, -dzdy, 1.0
			inv := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			return dist, nx * inv, ny * inv, nz * inv, true
		}
		return 0, 0, 0, 1, false
	}
	spec3 := config.NewVehicleDefault()
	chassis3 := newTestVehicleChassis(1500.0, 0, 0, 12.0, 40.0, 18.0, 14.0)
	veh3 := newTestVehicleFromSpec(chassis3, slopedBumpyRaycast, spec3)
	chassis3.SetDt(dt)
	for range 60 {
		veh3.Update(dt)
		stepTestChassis(chassis3)
	}
	prevVx, prevVy, prevWx, prevWy = 0, 0, 0, 0
	vxFlips, vyFlips, wxFlips, wyFlips = 0, 0, 0, 0
	maxAbsVx, maxAbsVy, maxAbsWx, maxAbsWy = 0, 0, 0, 0
	for range 120 {
		veh3.Update(dt)
		stepTestChassis(chassis3)
		vx, vy, _ := chassis3.GetVelocity()
		wx, wy, _ := chassis3.GetAngularVelocity()
		if prevVx*vx < 0 && math.Abs(vx) > 0.01 {
			vxFlips++
		}
		if prevVy*vy < 0 && math.Abs(vy) > 0.01 {
			vyFlips++
		}
		if prevWx*wx < 0 && math.Abs(wx) > 0.01 {
			wxFlips++
		}
		if prevWy*wy < 0 && math.Abs(wy) > 0.01 {
			wyFlips++
		}
		prevVx, prevVy, prevWx, prevWy = vx, vy, wx, wy
		maxAbsVx = math.Max(maxAbsVx, math.Abs(vx))
		maxAbsVy = math.Max(maxAbsVy, math.Abs(vy))
		maxAbsWx = math.Max(maxAbsWx, math.Abs(wx))
		maxAbsWy = math.Max(maxAbsWy, math.Abs(wy))
	}
	if maxAbsVx > 1.0 || maxAbsVy > 0.1 || maxAbsWx > 0.05 || maxAbsWy > 0.25 || vxFlips > 2 || vyFlips > 2 || wxFlips > 2 || wyFlips > 2 {
		t.Fatalf("uneven slope standstill oscillation detected: max=(vx=%.4f, vy=%.4f, wx=%.4f, wy=%.4f) flips=(vx=%d, vy=%d, wx=%d, wy=%d)",
			maxAbsVx, maxAbsVy, maxAbsWx, maxAbsWy, vxFlips, vyFlips, wxFlips, wyFlips)
	}

	// 4. Quake 2 real GForce = 490.0 standstill stability (bottomed-out suspension test)
	q2Chassis := rigid_body.NewEntity(1500.0, 0.0, 0.5, int(rigid_body.CombineAverage), int(rigid_body.CombineAverage), 490.0)
	q2Chassis.Rebuild(-20.0, -9.0, 5.0, 40.0, 18.0, 14.0)
	q2Chassis.SetKeepUpright(false)
	q2Chassis.SetOnGround(false)
	q2Chassis.WakeUp()
	spec4 := config.NewVehicleDefault()
	veh4 := newTestVehicleFromSpec(q2Chassis, flatFloorRaycast, spec4)
	q2Chassis.SetDt(dt)
	for range 60 {
		veh4.Update(dt)
		stepTestChassis(q2Chassis)
	}
	var maxAbsVz, maxAbsVx4, maxAbsVy4, maxAbsWx4, maxAbsWy4 float64
	var vzFlips, vx4Flips, vy4Flips, wx4Flips, wy4Flips int
	var prevVz, prevVx4, prevVy4, prevWx4, prevWy4 float64
	for range 120 {
		veh4.Update(dt)
		stepTestChassis(q2Chassis)
		_, _, cz4 := q2Chassis.GetCenter()
		_, _, d4 := q2Chassis.GetSize()
		if cz4-0.5*d4 <= 0.0 {
			t.Fatalf("Q2 GForce=490 chassis AABB hit floor collider (minZ=%.3f), causing rigid-body bounce", cz4-0.5*d4)
		}
		vx4, vy4, vz := q2Chassis.GetVelocity()
		wx4, wy4, _ := q2Chassis.GetAngularVelocity()
		if prevVz*vz < 0 && math.Abs(vz) > 0.05 {
			vzFlips++
		}
		if prevVx4*vx4 < 0 && math.Abs(vx4) > 0.01 {
			vx4Flips++
		}
		if prevVy4*vy4 < 0 && math.Abs(vy4) > 0.01 {
			vy4Flips++
		}
		if prevWx4*wx4 < 0 && math.Abs(wx4) > 0.01 {
			wx4Flips++
		}
		if prevWy4*wy4 < 0 && math.Abs(wy4) > 0.01 {
			wy4Flips++
		}
		prevVz, prevVx4, prevVy4, prevWx4, prevWy4 = vz, vx4, vy4, wx4, wy4
		maxAbsVz = math.Max(maxAbsVz, math.Abs(vz))
		maxAbsVx4 = math.Max(maxAbsVx4, math.Abs(vx4))
		maxAbsVy4 = math.Max(maxAbsVy4, math.Abs(vy4))
		maxAbsWx4 = math.Max(maxAbsWx4, math.Abs(wx4))
		maxAbsWy4 = math.Max(maxAbsWy4, math.Abs(wy4))
	}
	if maxAbsVz > 1.0 || maxAbsVx4 > 0.1 || maxAbsVy4 > 0.1 || maxAbsWx4 > 0.05 || maxAbsWy4 > 0.05 ||
		vzFlips > 4 || vx4Flips > 4 || vy4Flips > 4 || wx4Flips > 4 || wy4Flips > 4 {
		t.Fatalf("Q2 GForce=490 standstill vibration detected: max=(vx=%.4f, vy=%.4f, vz=%.4f, wx=%.4f, wy=%.4f) flips=(%d,%d,%d,%d,%d)",
			maxAbsVx4, maxAbsVy4, maxAbsVz, maxAbsWx4, maxAbsWy4, vx4Flips, vy4Flips, vzFlips, wx4Flips, wy4Flips)
	}

	// 5. Q2 GForce=490 after first acceleration and coasting (releasing W without braking)
	veh4.SetThrottle(1.0)
	for range 30 {
		veh4.Update(dt)
		stepTestChassis(q2Chassis)
	}
	veh4.SetThrottle(0.0)
	maxAbsVz, maxAbsVx4, maxAbsVy4, maxAbsWx4, maxAbsWy4 = 0, 0, 0, 0, 0
	vzFlips, vx4Flips, vy4Flips, wx4Flips, wy4Flips = 0, 0, 0, 0, 0
	prevVz, prevVx4, prevVy4, prevWx4, prevWy4 = 0, 0, 0, 0, 0
	for range 120 {
		veh4.Update(dt)
		stepTestChassis(q2Chassis)
		vx4, vy4, vz := q2Chassis.GetVelocity()
		wx4, wy4, _ := q2Chassis.GetAngularVelocity()
		if prevVz*vz < 0 && math.Abs(vz) > 0.05 {
			vzFlips++
		}
		if prevVx4*vx4 < 0 && math.Abs(vx4) > 0.05 {
			vx4Flips++
		}
		if prevVy4*vy4 < 0 && math.Abs(vy4) > 0.05 {
			vy4Flips++
		}
		if prevWx4*wx4 < 0 && math.Abs(wx4) > 0.01 {
			wx4Flips++
		}
		if prevWy4*wy4 < 0 && math.Abs(wy4) > 0.01 {
			wy4Flips++
		}
		prevVz, prevVx4, prevVy4, prevWx4, prevWy4 = vz, vx4, vy4, wx4, wy4
		maxAbsVz = math.Max(maxAbsVz, math.Abs(vz))
		maxAbsVx4 = math.Max(maxAbsVx4, math.Abs(vx4))
		maxAbsVy4 = math.Max(maxAbsVy4, math.Abs(vy4))
		maxAbsWx4 = math.Max(maxAbsWx4, math.Abs(wx4))
		maxAbsWy4 = math.Max(maxAbsWy4, math.Abs(wy4))
	}
	if maxAbsVz > 2.0 || maxAbsVy4 > 0.5 || maxAbsWx4 > 0.05 || maxAbsWy4 > 0.35 ||
		vzFlips > 4 || vx4Flips > 0 || vy4Flips > 2 || wx4Flips > 2 || wy4Flips > 4 {
		t.Fatalf("Q2 GForce=490 post-accel coasting vibration detected: max=(vx=%.4f, vy=%.4f, vz=%.4f, wx=%.4f, wy=%.4f) flips=(%d,%d,%d,%d,%d)",
			maxAbsVx4, maxAbsVy4, maxAbsVz, maxAbsWx4, maxAbsWy4, vx4Flips, vy4Flips, vzFlips, wx4Flips, wy4Flips)
	}
}

func TestVehicleDefaultConfigStraightAccel(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	veh.SetThrottle(1.0)
	prevVx := 0.0
	for tick := 0; tick < 180; tick++ {
		veh.Update(dt)
		stepTestChassis(chassis)
		vx, vy, _ := chassis.GetVelocity()
		_, _, wz := chassis.GetAngularVelocity()
		if math.Abs(wz) > 0.1 || math.Abs(vy) > 1.0 {
			t.Fatalf("tick %d: straight accel yaw/lateral wobble vx=%.2f vy=%.2f wz=%.4f gear=%d rpm=%.2f",
				tick, vx, vy, wz, veh.GetGear(), veh.GetRPM())
		}
		if tick > 10 && vx < prevVx-15.0 {
			t.Fatalf("tick %d: straight accel stalled/dropped speed prevVx=%.2f vx=%.2f gear=%d rpm=%.2f",
				tick, prevVx, vx, veh.GetGear(), veh.GetRPM())
		}
		prevVx = vx
	}
	vx, _, _ := chassis.GetVelocity()
	if vx < 10.0 {
		t.Fatalf("expected strong straight acceleration with NewVehicleDefault, got vx=%.2f gear=%d rpm=%.2f",
			vx, veh.GetGear(), veh.GetRPM())
	}
}

func TestVehicleDefaultConfigUnevenFloorAccel(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	// Simulate slight BSP floor unevenness (0.05u wave along X/Y)
	bumpyRaycast := func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (float64, float64, float64, float64, bool) {
		if dirZ >= -1e-6 {
			return 0, 0, 0, 1, false
		}
		floorZ := 0.05 * math.Sin(fromX*0.1+fromY*0.15)
		dist := (fromZ - floorZ) / (-dirZ)
		if dist >= 0.0 && dist <= maxDist {
			return dist, 0, 0, 1, true
		}
		return 0, 0, 0, 1, false
	}

	spec := config.NewVehicleDefault()
	chassis := newTestVehicleChassis(1500.0, 0, 0, 12.0, 40.0, 18.0, 14.0)
	veh := newTestVehicleFromSpec(chassis, bumpyRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	veh.SetThrottle(1.0)
	var maxAbsWz float64
	for tick := 0; tick < 180; tick++ {
		veh.Update(dt)
		stepTestChassis(chassis)
		_, _, wz := chassis.GetAngularVelocity()
		maxAbsWz = math.Max(maxAbsWz, math.Abs(wz))
	}
	vx, _, _ := chassis.GetVelocity()
	if maxAbsWz > 0.50 || vx < 10.0 {
		t.Fatalf("uneven floor straight accel wobble/stall: vx=%.2f maxAbsWz=%.4f", vx, maxAbsWz)
	}

	// Releasing throttle must stop acceleration immediately (must not stay accelerating)
	veh.SetThrottle(0.0)
	veh.Update(dt)
	stepTestChassis(chassis)
	vAfterRelease, _, _ := chassis.GetVelocity()
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vCoasting, _, _ := chassis.GetVelocity()
	if vCoasting >= vAfterRelease {
		t.Fatalf("expected vehicle to decelerate after releasing throttle, got before=%.2f after=%.2f", vAfterRelease, vCoasting)
	}
}

func TestVehicleReverseReleaseDecelerates(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Engage reverse via SetBrake(1.0) from standstill
	veh.SetBrake(1.0)
	for range 90 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vxRev, _, _ := chassis.GetVelocity()
	if vxRev >= -5.0 {
		t.Fatalf("expected reverse acceleration, got vx=%.2f gear=%d rpm=%.2f", vxRev, veh.GetGear(), veh.GetRPM())
	}

	// Release reverse/brake: vehicle must not continue accelerating backward
	vxBeforeRelease, _, _ := chassis.GetVelocity()
	veh.SetBrake(0.0)
	veh.Update(dt)
	stepTestChassis(chassis)
	vAfterRelease, _, _ := chassis.GetVelocity()
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vCoasting, _, _ := chassis.GetVelocity()
	if vCoasting <= vxBeforeRelease || vCoasting <= vAfterRelease {
		t.Fatalf("expected vehicle to decelerate after releasing reverse, got before=%.3f frame1=%.3f frame30=%.3f",
			vxBeforeRelease, vAfterRelease, vCoasting)
	}
}

func TestVehicleUphillSlope(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	// Flat floor for x <= 20, then 15 degree uphill slope for x > 20
	slopeAngle := 15.0 * math.Pi / 180.0
	sinS := math.Sin(slopeAngle)
	cosS := math.Cos(slopeAngle)
	tanS := sinS / cosS
	slopeRaycast := func(fromX, fromY, fromZ, dirX, dirY, dirZ, maxDist float64) (float64, float64, float64, float64, bool) {
		if fromX <= 20.0 {
			if dirZ >= -1e-6 {
				return 0, 0, 0, 1, false
			}
			dist := fromZ / (-dirZ)
			if dist >= 0.0 && dist <= maxDist {
				return dist, 0, 0, 1, true
			}
			return 0, 0, 0, 1, false
		}
		denom := dirZ - dirX*tanS
		if math.Abs(denom) < 1e-6 {
			return 0, 0, 0, 1, false
		}
		dist := -(fromZ - (fromX-20.0)*tanS) / denom
		if dist >= 0.0 && dist <= maxDist {
			return dist, -sinS, 0.0, cosS, true
		}
		return 0, 0, 0, 1, false
	}

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()

	spec.Engine.MaxTorque = 65000.0
	for _, w := range spec.Wheels {
		w.MaxBrakeTorque = 350000.0
	}
	veh := newTestVehicleFromSpec(chassis, slopeRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	veh.SetThrottle(1.0)
	for range 120 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vx, _, vz := chassis.GetVelocity()
	if vx < 2.0 || vz < 0.5 {
		t.Fatalf("expected vehicle to climb 15 deg uphill slope under GForce=490, got vx=%.2f vz=%.2f", vx, vz)
	}
}

func TestVehicleAntiRollLoadTransferAndReverseDiffSign(t *testing.T) {
	// 1. Verify AntiRollBar transfers normal load to outer/inner wheels' GetNormalLoad()
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)
	wL := veh.GetWheelAt(0)
	wR := veh.GetWheelAt(1)
	wL.inContact = true
	wR.inContact = true
	wL.suspension.suspensionForce = 4000.0
	wR.suspension.suspensionForce = 4000.0
	// Compress left wheel more than right wheel
	wL.suspension.suspensionLength = wL.suspension.suspensionRestLength - 0.3
	wR.suspension.suspensionLength = wR.suspension.suspensionRestLength - 0.1
	veh.ctx.Compute(1.0 / 60.0)
	veh.GetDifferential(0).ComputeAntiRollBar()
	if !(wL.GetNormalLoad() > 4000.0 && wR.GetNormalLoad() < 4000.0) {
		t.Fatalf("expected anti-roll load transfer to GetNormalLoad (L>4000, R<4000), got L=%.1f R=%.1f",
			wL.GetNormalLoad(), wR.GetNormalLoad())
	}

	// 2. Verify AWD center differential transfers reverse torque from faster-spinning rear axle to slower front axle
	for i := range 4 {
		w := veh.GetWheelAt(i)
		w.isDrive = true
		w.inContact = true
		w.SetAntiRollLoad(0.0)
		w.suspension.suspensionForce = 4000.0
	}
	veh.GetWheels().Finalize()
	veh.SetDifferential(0.5, 0.0, 0.0)
	veh.SetCenterLock(1.0)
	// Reversing: rear wheels spinning faster backward (-20) than front (-10)
	veh.GetWheelAt(0).angularVelocity = -10.0
	veh.GetWheelAt(1).angularVelocity = -10.0
	veh.GetWheelAt(2).angularVelocity = -20.0
	veh.GetWheelAt(3).angularVelocity = -20.0
	veh.differentials.Compute(-1000.0)
	frontT := veh.GetWheelAt(0).driveTorque + veh.GetWheelAt(1).driveTorque
	rearT := veh.GetWheelAt(2).driveTorque + veh.GetWheelAt(3).driveTorque
	if !(frontT < rearT && frontT < -500.0) {
		t.Fatalf("expected center diff in reverse to send more negative torque to slower front axle, got front=%.1f rear=%.1f",
			frontT, rearT)
	}
}

func TestVehicleABSEBDModulationAndSwitch(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	spec := config.NewVehicleDefault()
	spec.Engine.MaxTorque = 350.0
	spec.MaxSpeed = 40.0
	spec.AntiRollBarStiffness = 2000.0
	spec.WheelHalfWidthScale = 0.4
	spec.WheelFrontDistScale = 0.35
	spec.WheelRearDistScale = 0.35
	spec.WheelDownDist = 0.2
	for _, w := range spec.Wheels {
		w.Radius = 0.4
		w.RestLen = 0.6
		w.MaxTravel = 1.0
		w.Stiffness = 28000.0
		w.DampComp = 2200.0
		w.DampReb = 3200.0
		w.Grip = 2.0
		w.CornerStiff = 15.0
		w.BrakeBias = 0.60
		w.MaxBrakeTorque = 10000.0
	}
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)

	// 1. Enable ABS/EBD switch and verify EBD scales brake torque by normal load and ABS reduces torque when slip > 0.15
	veh.SetABSEnabled(true)
	veh.SetEBDEnabled(true)
	b := veh.GetWheelAt(0).GetBrake()
	b.Compute(1.0, false) // requested = 6000 Nm
	// High normal load (EBD boosts up to 1.35x) with safe slip
	effHigh := b.Modulate(-0.05, 20.0, 6000.0, 4000.0)
	// Low normal load (EBD reduces) with safe slip
	effLow := b.Modulate(-0.05, 20.0, 2000.0, 4000.0)
	if !(effHigh > 6000.0 && effLow < 6000.0) {
		t.Fatalf("expected EBD to scale brake torque with load (high>6000, low<6000), got high=%.1f low=%.1f", effHigh, effLow)
	}
	// Excessive braking slip (-0.45) triggers ABS modulation
	effABS := b.Modulate(-0.45, 20.0, 4000.0, 4000.0)
	if !b.IsABSActive() || effABS >= 6000.0 {
		t.Fatalf("expected ABS active and modulated torque < 6000 under -0.45 slip, active=%v eff=%.1f", b.IsABSActive(), effABS)
	}

	// 2. Switch ABS and EBD off: torque must equal requested 6000 Nm even under heavy slip and low load
	veh.SetABSEnabled(false)
	veh.SetEBDEnabled(false)
	if b.IsABSEnabled() || b.IsEBDEnabled() {
		t.Fatal("expected ABS and EBD switches to report disabled")
	}
	effOff := b.Modulate(-0.45, 20.0, 2000.0, 4000.0)
	if b.IsABSActive() || math.Abs(effOff-6000.0) > 1e-6 {
		t.Fatalf("expected unmodulated 6000 Nm with ABS/EBD off, active=%v eff=%.1f", b.IsABSActive(), effOff)
	}

	// 3. Dynamic braking test with ABS/EBD enabled: accelerates, then brakes hard without error
	veh.SetABSEnabled(true)
	veh.SetEBDEnabled(true)
	veh.SetThrottle(1.0)
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vxBeforeBrake, _, _ := chassis.GetVelocity()
	veh.SetThrottle(0.0)
	veh.SetBrake(1.0)
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vxAfterBrake, _, _ := chassis.GetVelocity()
	if vxAfterBrake >= vxBeforeBrake {
		t.Fatalf("expected vehicle to decelerate with ABS/EBD active, before=%.2f after=%.2f", vxBeforeBrake, vxAfterBrake)
	}
}

func TestVehicleSmoothForwardReverseTransition(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Accelerate forward, then switch to reverse, then back to forward; track max single-frame dvx
	veh.SetThrottle(1.0)
	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	prevVx, _, _ := chassis.GetVelocity()
	var maxStepDv float64
	veh.SetThrottle(0.0)
	veh.SetBrake(1.0)
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
		vx, _, _ := chassis.GetVelocity()
		maxStepDv = math.Max(maxStepDv, math.Abs(vx-prevVx))
		prevVx = vx
	}
	veh.SetBrake(0.0)
	veh.SetThrottle(1.0)
	for range 60 {
		veh.Update(dt)
		stepTestChassis(chassis)
		vx, _, _ := chassis.GetVelocity()
		maxStepDv = math.Max(maxStepDv, math.Abs(vx-prevVx))
		prevVx = vx
	}

	// Single-frame velocity step at 60 Hz must stay bounded (no violent 1-frame torque spike)
	if maxStepDv > 8.0 {
		t.Fatalf("violent acceleration spike during forward/reverse transition: maxStepDv=%.3f", maxStepDv)
	}

	// Direct direction flip (+1 -> -1): currentDrive must snap to 0 immediately (never stay positive)
	veh.SetBrake(0.0)
	veh.SetThrottle(1.0)
	for range 10 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	veh.SetThrottle(-1.0)
	veh.Update(dt)
	if veh.currentDriveInput > 0.0 {
		t.Fatalf("expected currentDrive to snap <= 0 immediately on direction reversal, got %.4f", veh.currentDriveInput)
	}
}

func TestVehicleCollisionRecoveryForwardDrive(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	// Simulate post-collision backward rebound (-25 m/s) while holding W (forward throttle)
	chassis.SetV(-25.0, 0.0, 0.0)
	veh.SetThrottle(1.0)
	for range 240 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}

	vx, _, _ := chassis.GetVelocity()
	if vx < 5.0 || veh.GetGear() < 1 {
		t.Fatalf("expected vehicle to recover from backward collision impulse using W, got vx=%.2f gear=%d",
			vx, veh.GetGear())
	}
}

func TestVehicleBrakingGForce490(t *testing.T) {
	rigid_body.SetFps(120)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 120.0

	spec := config.NewVehicleDefault()
	chassis := rigid_body.NewEntity(1500.0, 0.2, 0.5, 0, 0, 490.0)
	chassis.Rebuild(-20.0, -9.0, 12.0-7.0, 40.0, 18.0, 14.0)
	chassis.SetKeepUpright(false)
	chassis.SetOnGround(false)
	chassis.WakeUp()
	veh := newTestVehicleFromSpec(chassis, flatFloorRaycast, spec)
	chassis.SetDt(dt)

	for range 30 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	chassis.SetV(80.0, 0.0, 0.0)
	veh.SetBrake(1.0)
	for range 60 { // 0.5s braking at 120 Hz
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	vx, _, _ := chassis.GetVelocity()
	if vx > 30.0 {
		t.Fatalf("expected strong braking under GForce=490 at 120 Hz (80 -> <30 in 0.5s), got vx=%.2f", vx)
	}
}

func TestVehicleAerodynamicsPerAxleAndDrag(t *testing.T) {
	rigid_body.SetFps(60)
	defer rigid_body.SetFps(120)
	dt := 1.0 / 60.0

	// 1. Rear-biased downforce loads rear axle more than front axle and generates nose-up pitch (wy < 0)
	chassis := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh := newTestVehicle(chassis)
	veh.SetAerodynamics(0.2, 1.0, 0.5)
	chassis.SetDt(dt)
	for range 20 {
		veh.Update(dt)
		stepTestChassis(chassis)
	}
	chassis.SetV(30.0, 0.0, 0.0)
	veh.Update(dt)
	fFront, fRear, fDrag := veh.GetAerodynamics().GetLastForces()
	if !(fRear > fFront && fFront > 0.0 && fDrag > 0.0) {
		t.Fatalf("expected rear-biased downforce & positive drag, got front=%.1f rear=%.1f drag=%.1f", fFront, fRear, fDrag)
	}
	stepTestChassis(chassis)
	_, wyRearWing, _ := chassis.GetAngularVelocity()
	if wyRearWing >= 0.0 {
		t.Fatalf("expected rear-biased downforce to pitch nose up (wy < 0), got wy=%.4f", wyRearWing)
	}

	// 2. Front-biased downforce pitches nose down (wy > 0)
	chassis2 := newTestVehicleChassis(1500.0, 0, 0, 0.8, 4.2, 1.8, 1.4)
	veh2 := newTestVehicle(chassis2)
	veh2.SetAerodynamics(1.0, 0.2, 0.5)
	chassis2.SetDt(dt)
	for range 20 {
		veh2.Update(dt)
		stepTestChassis(chassis2)
	}
	chassis2.SetV(30.0, 0.0, 0.0)
	veh2.Update(dt)
	stepTestChassis(chassis2)
	_, wyFrontWing, _ := chassis2.GetAngularVelocity()
	if wyFrontWing <= 0.0 {
		t.Fatalf("expected front-biased downforce to pitch nose down (wy > 0), got wy=%.4f", wyFrontWing)
	}

	// 3. Quadratic drag decelerates coasting vehicle at speed
	vxAfterDrag, _, _ := chassis2.GetVelocity()
	if vxAfterDrag >= 30.0 {
		t.Fatalf("expected aerodynamic drag to decelerate vehicle from 30.0, got vx=%.3f", vxAfterDrag)
	}
}

func TestVehicleSixBySixCenterDiffKinematicTransfer(t *testing.T) {
	ds := NewDifferentials(3, 0.34, 0.0, 0.0, 2000.0)
	ds.SetDifferential(1.0/3.0, 0.0, 0.0)
	ds.SetCenterLock(1.0)

	makeAxleWheel := func(axle int, omega float64) *Wheel {
		s := NewSuspension(0.6, 1.0, 28000.0, 2200.0, 3200.0)
		s.suspensionForce = 4000.0
		b := NewBrake(false, 0.5, 6000.0)
		w := NewWheel(flatFloorRaycast, s, b, 0.4, 2.0, 15.0, axle, axle == 0, false, true)
		w.inContact = true
		w.angularVelocity = omega
		return w
	}

	// Axle 0 and 2 have normal traction (omega=10), Axle 1 is spinning faster (omega=30)
	w0L, w0R := makeAxleWheel(0, 10.0), makeAxleWheel(0, 10.0)
	w1L, w1R := makeAxleWheel(1, 30.0), makeAxleWheel(1, 30.0)
	w2L, w2R := makeAxleWheel(2, 10.0), makeAxleWheel(2, 10.0)
	ds.AddWheel(w0L, true)
	ds.AddWheel(w0R, false)
	ds.AddWheel(w1L, true)
	ds.AddWheel(w1R, false)
	ds.AddWheel(w2L, true)
	ds.AddWheel(w2R, false)

	ds.Compute(3000.0)
	t0 := w0L.driveTorque + w0R.driveTorque
	t1 := w1L.driveTorque + w1R.driveTorque
	t2 := w2L.driveTorque + w2R.driveTorque

	if !(t0 > 1000.0 && t2 > 1000.0 && t1 < 1000.0) {
		t.Fatalf("expected 6x6 center diff to transfer torque away from spinning middle axle (t1<1000, t0/t2>1000), got t0=%.1f t1=%.1f t2=%.1f",
			t0, t1, t2)
	}
	if math.Abs((t0+t1+t2)-3000.0) > 1e-6 {
		t.Fatalf("expected exact torque conservation 3000.0, got %.4f", t0+t1+t2)
	}

	// Verify Vehicle supports distinct per-axle longitudinal mounting offsets for 6x6
	chassis := newTestVehicleChassis(3000.0, 0, 0, 0.8, 6.0, 2.0, 1.4)
	wheels := NewWheelsStore()
	eng := NewEngine(800, 7000, 6850, 0.12, 0.08, 1000)
	tr := NewTransmission(eng, _gearTopFractions, _gearTorqueMults, []float64{3.4, 2.15, 1.5, 1.12, 0.88}, 3.45, 3.55, 2.0, 0.65, 40.0)
	diffs := NewDifferentials(3, 1.0/3.0, 0.0, 0.0, 2000.0)
	steer := NewSteer(0.6, 10.0)
	veh := NewVehicle(chassis, flatFloorRaycast, wheels, eng, tr, diffs, steer, 0.0, 5.0)
	veh.Setup(0.4, 0.35, 0.35, 0.2)
	veh.SetAxleOffsets([]float64{2.4, -0.4, -2.2})
	for axle := range 3 {
		for _, left := range []bool{true, false} {
			s := NewSuspension(0.6, 1.0, 28000, 2200, 3200)
			b := NewBrake(false, 0.33, 6000)
			w := NewWheel(flatFloorRaycast, s, b, 0.4, 2.0, 15.0, axle, axle == 0, axle == 0, true)
			veh.AddWheel(w, axle == 0, left)
		}
	}
	hx0, _, _ := veh.GetWheelAt(0).GetHardpoint()
	hx1, _, _ := veh.GetWheelAt(2).GetHardpoint()
	hx2, _, _ := veh.GetWheelAt(4).GetHardpoint()
	if math.Abs(hx0-2.4) > 1e-6 || math.Abs(hx1-(-0.4)) > 1e-6 || math.Abs(hx2-(-2.2)) > 1e-6 {
		t.Fatalf("expected 6x6 per-axle X offsets (2.4, -0.4, -2.2), got (%.2f, %.2f, %.2f)", hx0, hx1, hx2)
	}
}

func TestEulerFromQuaternion(t *testing.T) {
	// 1. Pure +90 deg roll around X must not trigger gimbal lock
	s45 := math.Sqrt(0.5)
	yaw, pitch, roll := EulerFromQuaternion(s45, 0, 0, s45)
	if math.Abs(roll-math.Pi/2) > 1e-6 || math.Abs(pitch) > 1e-6 || math.Abs(yaw) > 1e-6 {
		t.Fatalf("expected pure +90 deg roll (0, 0, pi/2), got yaw=%.4f pitch=%.4f roll=%.4f", yaw, pitch, roll)
	}

	// 2. Pitch = +90 deg gimbal lock with 60 deg yaw (q = q_z(60 deg) * q_y(+90 deg), k*j = -i)
	y30 := math.Sin(math.Pi / 6)
	w30 := math.Cos(math.Pi / 6)
	qx := -s45 * y30
	qy := s45 * w30
	qz := s45 * y30
	qw := s45 * w30
	yaw, pitch, roll = EulerFromQuaternion(qx, qy, qz, qw)
	if math.Abs(pitch-math.Pi/2) > 1e-6 || math.Abs(roll) > 1e-6 || math.Abs(yaw-math.Pi/3) > 1e-6 {
		t.Fatalf("expected gimbal lock (pi/3, pi/2, 0), got yaw=%.4f pitch=%.4f roll=%.4f", yaw, pitch, roll)
	}
}
